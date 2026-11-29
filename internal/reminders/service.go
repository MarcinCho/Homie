package reminders

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/SherClockHolmes/webpush-go"

	"mealplan/internal/auth"
	"mealplan/internal/domain"
	"mealplan/internal/store"
)

const (
	maxEndpointLen  = 2048
	maxKeyLen       = 512
	vapidSubscriber = "mailto:marcin.chowaniec@outlook.com"
	pushTTLSeconds  = 3600
	docWindowDays   = 7
)

// SettingsView represents a user's reminder settings and push readiness.
type SettingsView struct {
	Enabled        bool
	Hour           int
	VAPIDPublicKey string
	PushActive     bool
}

// Service manages user reminder settings, Web Push subscriptions, VAPID keys, and push delivery.
type Service struct {
	st         *store.Store
	now        func() time.Time
	httpClient webpush.HTTPClient
	log        *slog.Logger
}

// New constructs a reminders Service.
func New(st *store.Store, now func() time.Time, log *slog.Logger) *Service {
	if now == nil {
		now = time.Now
	}
	if log == nil {
		log = slog.Default()
	}
	return &Service{
		st:         st,
		now:        now,
		httpClient: &http.Client{Timeout: 15 * time.Second},
		log:        log,
	}
}

// WithHTTPClient overrides the HTTP client used to deliver Web Push requests (useful for tests).
func (s *Service) WithHTTPClient(c webpush.HTTPClient) *Service {
	if c != nil {
		s.httpClient = c
	}
	return s
}

// GetSettings returns the user's reminder settings, VAPID public key (empty if not yet initialized), and push status.
func (s *Service) GetSettings(ctx context.Context, p auth.Principal) (SettingsView, error) {
	rs, err := s.st.ReminderSettings(ctx, p.UserID)
	if err != nil {
		return SettingsView{}, err
	}
	pubKey := ""
	keys, err := s.st.PushKeys(ctx)
	if err == nil {
		pubKey = keys.PublicKey
	} else if !errors.Is(err, store.ErrNotFound) {
		return SettingsView{}, err
	}
	active, err := s.st.HasPushSubscription(ctx, p.UserID)
	if err != nil {
		return SettingsView{}, err
	}
	return SettingsView{
		Enabled:        rs.Enabled,
		Hour:           rs.Hour,
		VAPIDPublicKey: pubKey,
		PushActive:     active,
	}, nil
}

// SaveSettings validates and persists the user's reminder settings, lazily initializing VAPID keys when enabled.
func (s *Service) SaveSettings(ctx context.Context, p auth.Principal, enabled bool, hour int) (SettingsView, error) {
	if hour < 0 || hour > 23 {
		return SettingsView{}, fmt.Errorf("%w: hour must be between 0 and 23", domain.ErrInvalid)
	}
	if err := s.st.UpsertReminderSettings(ctx, domain.ReminderSettings{
		UserID:    p.UserID,
		Enabled:   enabled,
		Hour:      hour,
		UpdatedAt: s.now().UTC(),
	}); err != nil {
		return SettingsView{}, err
	}
	if enabled {
		if _, err := s.EnsureVAPIDKeys(ctx); err != nil {
			return SettingsView{}, err
		}
	}
	return s.GetSettings(ctx, p)
}

// Subscribe validates and upserts a Web Push subscription for the current user.
func (s *Service) Subscribe(ctx context.Context, p auth.Principal, endpoint, p256dh, authKey string) error {
	endpoint = strings.TrimSpace(endpoint)
	p256dh = strings.TrimSpace(p256dh)
	authKey = strings.TrimSpace(authKey)

	if err := validateEndpoint(endpoint); err != nil {
		return err
	}
	if err := validatePushKey(p256dh, "p256dh"); err != nil {
		return err
	}
	if err := validatePushKey(authKey, "auth"); err != nil {
		return err
	}
	if _, err := s.EnsureVAPIDKeys(ctx); err != nil {
		return err
	}
	return s.st.UpsertPushSubscription(ctx, domain.PushSubscription{
		ID:        auth.NewID(),
		UserID:    p.UserID,
		Endpoint:  endpoint,
		P256dh:    p256dh,
		Auth:      authKey,
		CreatedAt: s.now().UTC(),
	})
}

// Unsubscribe removes the user's subscription for the given endpoint (idempotent).
func (s *Service) Unsubscribe(ctx context.Context, p auth.Principal, endpoint string) error {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return nil
	}
	return s.st.DeletePushSubscription(ctx, p.UserID, endpoint)
}

// EnsureVAPIDKeys returns the server's singleton VAPID keypair, generating it lazily on first use.
func (s *Service) EnsureVAPIDKeys(ctx context.Context) (domain.PushKeys, error) {
	keys, err := s.st.PushKeys(ctx)
	if err == nil {
		return keys, nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return domain.PushKeys{}, err
	}
	priv, pub, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		return domain.PushKeys{}, fmt.Errorf("generate vapid keys: %w", err)
	}
	return s.st.InsertPushKeysIfAbsent(ctx, domain.PushKeys{
		PublicKey:  pub,
		PrivateKey: priv,
		CreatedAt:  s.now().UTC(),
	})
}

type pushPayload struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
}

// SendNotification encrypts (RFC 8291) and sends a Web Push notification to one subscription.
// Returns removed=true when the push service responds with 404 or 410 and the subscription was deleted.
func (s *Service) SendNotification(ctx context.Context, sub domain.PushSubscription, keys domain.PushKeys, title, body string) (removed bool, err error) {
	raw, err := json.Marshal(pushPayload{
		Title: title,
		Body:  body,
		URL:   "/",
	})
	if err != nil {
		return false, err
	}
	resp, err := webpush.SendNotificationWithContext(ctx, raw, &webpush.Subscription{
		Endpoint: sub.Endpoint,
		Keys: webpush.Keys{
			P256dh: sub.P256dh,
			Auth:   sub.Auth,
		},
	}, &webpush.Options{
		HTTPClient:      s.httpClient,
		Subscriber:      vapidSubscriber,
		VAPIDPublicKey:  keys.PublicKey,
		VAPIDPrivateKey: keys.PrivateKey,
		TTL:             pushTTLSeconds,
	})
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
		if delErr := s.st.DeletePushSubscriptionByID(ctx, sub.ID); delErr != nil {
			return false, delErr
		}
		return true, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false, fmt.Errorf("push service returned status %d", resp.StatusCode)
	}
	return false, nil
}

func validateEndpoint(raw string) error {
	if raw == "" || len(raw) > maxEndpointLen {
		return fmt.Errorf("%w: invalid push endpoint", domain.ErrInvalid)
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return fmt.Errorf("%w: push endpoint must be an http(s) URL", domain.ErrInvalid)
	}
	return nil
}

func validatePushKey(raw, name string) error {
	if raw == "" || len(raw) > maxKeyLen {
		return fmt.Errorf("%w: invalid push key %s", domain.ErrInvalid, name)
	}
	if _, err := decodeBase64Any(raw); err != nil {
		return fmt.Errorf("%w: invalid base64 in push key %s", domain.ErrInvalid, name)
	}
	return nil
}

func decodeBase64Any(s string) ([]byte, error) {
	if b, err := base64.RawURLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	if b, err := base64.URLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	if b, err := base64.RawStdEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.StdEncoding.DecodeString(s)
}
