package auth

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"regexp"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"mealplan/internal/domain"
	"mealplan/internal/mail"
	"mealplan/internal/store"
)

var (
	ErrInvalidCredentials   = errors.New("auth: invalid credentials")
	ErrUnauthenticated      = errors.New("auth: unauthenticated")
	ErrForbidden            = errors.New("auth: forbidden")
	ErrSetupDone            = errors.New("auth: setup already done")
	ErrInviteInvalid        = errors.New("auth: invite invalid")
	ErrLoginTaken           = errors.New("auth: login taken")
	ErrInvalidInput         = errors.New("auth: invalid input")
	ErrRegistrationClosed   = errors.New("auth: registration closed")
	ErrEmailUnavailable     = errors.New("auth: email unavailable")
	ErrRegisterTokenInvalid = errors.New("auth: register token invalid")
	ErrResetTokenInvalid    = errors.New("auth: reset token invalid")
	ErrWrongPassword        = errors.New("auth: wrong current password")
	ErrHouseholdDisabled    = errors.New("auth: household disabled")
)

type RateLimitedError struct{ RetryAfter time.Duration }

func (e *RateLimitedError) Error() string { return "auth: rate limited" }

type Config struct {
	SessionIdle      time.Duration
	SessionMax       time.Duration
	InviteTTL        time.Duration
	RegisterTTL      time.Duration
	ResetTTL         time.Duration
	RegistrationOpen bool
	Mailer           mail.Mailer
	Log              *slog.Logger
	Hasher           Hasher
}

type Service struct {
	st           *store.Store
	cfg          Config
	now          func() time.Time
	log          *slog.Logger
	loginLimiter *Limiter
	ipLimiter    *Limiter
	verify       func(password, encoded string) (bool, error)
	hash         func(password string) (string, error)
	sem          chan struct{} // bounds concurrent argon2 work
	dummyHash    string        // verified against when the user does not exist, to equalize timing
}

func NewService(st *store.Store, cfg Config, now func() time.Time) (*Service, error) {
	if now == nil {
		now = time.Now
	}
	log := cfg.Log
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	dummy, err := cfg.Hasher.Hash("timing-equalization-password")
	if err != nil {
		return nil, err
	}
	return &Service{
		st: st, cfg: cfg, now: now, log: log,
		loginLimiter: NewLimiter(now, 5),
		ipLimiter:    NewLimiter(now, 30),
		dummyHash:    dummy,
		verify:       Verify,
		hash:         cfg.Hasher.Hash,
		sem:          make(chan struct{}, argonSlots()),
	}, nil
}

type SessionGrant struct {
	Token     string
	CSRFToken string
	ExpiresAt time.Time
}

type Principal struct {
	UserID        string
	Login         string
	DisplayName   string
	HouseholdID   string
	HouseholdName string
	SessionID     string
	CSRFToken     string
	Role          domain.Role
}

type SetupInput struct{ HouseholdName, Login, Password, DisplayName string }

type AcceptInput struct{ Login, Password, DisplayName string }

type InviteInfo struct {
	HouseholdName string
	Role          domain.Role
	ExpiresAt     time.Time
}

var loginRe = regexp.MustCompile(`^[a-z0-9._+@-]{3,64}$`)

func normalizeLogin(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func validateProfile(login, displayName string) error {
	if !loginRe.MatchString(login) {
		return fmt.Errorf("%w: login must be 3 to 64 characters of a-z, 0-9, '.', '_', '+', '@' or '-'", ErrInvalidInput)
	}
	if n := utf8.RuneCountInString(strings.TrimSpace(displayName)); n < 1 || n > 64 {
		return fmt.Errorf("%w: display name must be 1 to 64 characters", ErrInvalidInput)
	}
	return nil
}

func (s *Service) audit(ctx context.Context, householdID, userID, typ, details string) {
	_ = s.st.InsertAudit(ctx, domain.AuditEvent{
		ID: NewID(), HouseholdID: householdID, UserID: userID, Type: typ, Details: details, At: s.now(),
	})
}

func (s *Service) SetupRequired(ctx context.Context) (bool, error) {
	n, err := s.st.CountUsers(ctx)
	return n == 0, err
}

func (s *Service) Setup(ctx context.Context, in SetupInput) (SessionGrant, error) {
	login := normalizeLogin(in.Login)
	if err := validateProfile(login, in.DisplayName); err != nil {
		return SessionGrant{}, err
	}
	name, err := householdName(in.HouseholdName)
	if err != nil {
		return SessionGrant{}, err
	}
	if err := ValidatePassword(in.Password); err != nil {
		return SessionGrant{}, err
	}
	if need, err := s.SetupRequired(ctx); err != nil {
		return SessionGrant{}, err
	} else if !need {
		return SessionGrant{}, ErrSetupDone // cheap check before hashing; the store re-checks transactionally
	}
	hash, err := s.hashPassword(ctx, in.Password)
	if err != nil {
		return SessionGrant{}, err
	}
	now := s.now()
	h := domain.Household{ID: NewID(), Name: name, CreatedAt: now}
	u := domain.User{ID: NewID(), Login: login, PasswordHash: hash, DisplayName: strings.TrimSpace(in.DisplayName), CreatedAt: now}
	if err := s.st.CreateHouseholdWithAdmin(ctx, h, u, true); err != nil {
		if errors.Is(err, store.ErrSetupDone) {
			return SessionGrant{}, ErrSetupDone
		}
		return SessionGrant{}, err
	}
	s.audit(ctx, h.ID, u.ID, "setup", "")
	return s.startSession(ctx, u.ID)
}

func (s *Service) Login(ctx context.Context, login, password, ip string) (SessionGrant, error) {
	login = normalizeLogin(login)
	loginKey, ipKey := "login:"+login, "ip:"+ip
	if utf8.RuneCountInString(login) > 64 { // can never match loginRe; do not let it key a limiter entry
		s.ipLimiter.Fail(ipKey)
		return SessionGrant{}, ErrInvalidCredentials
	}
	for _, c := range []struct {
		l   *Limiter
		key string
	}{{s.loginLimiter, loginKey}, {s.ipLimiter, ipKey}} {
		if ok, wait := c.l.Allow(c.key); !ok {
			return SessionGrant{}, &RateLimitedError{RetryAfter: wait}
		}
	}

	u, err := s.st.UserByLogin(ctx, login)
	found := err == nil
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return SessionGrant{}, err
	}

	ok := false
	if utf8.RuneCountInString(password) <= MaxPasswordLen { // never hash oversized input
		hash := s.dummyHash
		if found {
			hash = u.PasswordHash
		}
		match, verr := s.verifyPassword(ctx, password, hash)
		if verr != nil && ctx.Err() != nil {
			return SessionGrant{}, ctx.Err()
		}
		ok = verr == nil && match && found
	}
	if !ok {
		s.loginLimiter.Fail(loginKey)
		s.ipLimiter.Fail(ipKey)
		s.audit(ctx, "", "", "login_failed", "ip="+ip)
		return SessionGrant{}, ErrInvalidCredentials
	}
	g, err := s.startSession(ctx, u.ID)
	if errors.Is(err, ErrInvalidCredentials) { // account without a household: indistinguishable from a wrong password
		s.loginLimiter.Fail(loginKey)
		s.ipLimiter.Fail(ipKey)
		s.audit(ctx, "", "", "login_failed", "ip="+ip)
		return SessionGrant{}, ErrInvalidCredentials
	}
	if err != nil {
		return SessionGrant{}, err
	}
	s.loginLimiter.Reset(loginKey)
	s.audit(ctx, "", u.ID, "login", "ip="+ip)
	return g, nil
}

func (s *Service) startSession(ctx context.Context, userID string) (SessionGrant, error) {
	hid, _, err := s.st.FirstMembership(ctx, userID)
	if errors.Is(err, store.ErrNotFound) {
		return SessionGrant{}, ErrInvalidCredentials
	}
	if err != nil {
		return SessionGrant{}, err
	}
	raw, hash, err := NewToken()
	if err != nil {
		return SessionGrant{}, err
	}
	csrf, _, err := NewToken()
	if err != nil {
		return SessionGrant{}, err
	}
	now := s.now()
	sess := domain.Session{
		ID: NewID(), UserID: userID, HouseholdID: hid, TokenHash: hash, CSRFToken: csrf,
		CreatedAt: now, LastSeen: now, ExpiresAt: now.Add(s.cfg.SessionMax),
	}
	if err := s.st.CreateSession(ctx, sess); err != nil {
		return SessionGrant{}, err
	}
	return SessionGrant{Token: raw, CSRFToken: csrf, ExpiresAt: sess.ExpiresAt}, nil
}

func (s *Service) Logout(ctx context.Context, rawToken string) error {
	sess, err := s.st.SessionByTokenHash(ctx, HashToken(rawToken))
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.st.DeleteSession(ctx, sess.ID)
}

func (s *Service) Authenticate(ctx context.Context, rawToken string) (Principal, error) {
	if rawToken == "" {
		return Principal{}, ErrUnauthenticated
	}
	sess, err := s.st.SessionByTokenHash(ctx, HashToken(rawToken))
	if errors.Is(err, store.ErrNotFound) {
		return Principal{}, ErrUnauthenticated
	}
	if err != nil {
		return Principal{}, err
	}
	now := s.now()
	if !now.Before(sess.ExpiresAt) || !now.Before(sess.LastSeen.Add(s.cfg.SessionIdle)) {
		_ = s.st.DeleteSession(ctx, sess.ID)
		return Principal{}, ErrUnauthenticated
	}
	role, err := s.st.RoleOf(ctx, sess.UserID, sess.HouseholdID)
	if errors.Is(err, store.ErrNotFound) {
		_ = s.st.DeleteSession(ctx, sess.ID)
		return Principal{}, ErrUnauthenticated
	}
	if err != nil {
		return Principal{}, err
	}
	user, err := s.st.UserByID(ctx, sess.UserID)
	if err != nil {
		return Principal{}, err
	}
	hh, err := s.st.HouseholdByID(ctx, sess.HouseholdID)
	if err != nil {
		return Principal{}, err
	}
	if hh.Disabled {
		return Principal{}, ErrHouseholdDisabled
	}
	if now.Sub(sess.LastSeen) > time.Minute {
		_ = s.st.TouchSession(ctx, sess.ID, now)
	}
	return Principal{
		UserID: user.ID, Login: user.Login, DisplayName: user.DisplayName, HouseholdID: hh.ID, HouseholdName: hh.Name,
		SessionID: sess.ID, CSRFToken: sess.CSRFToken, Role: role,
	}, nil
}

func requireAdmin(p Principal) error {
	if p.Role != domain.RoleAdmin {
		return ErrForbidden
	}
	return nil
}

func (s *Service) CreateInvite(ctx context.Context, p Principal, role domain.Role) (string, domain.Invite, error) {
	if err := requireAdmin(p); err != nil {
		return "", domain.Invite{}, err
	}
	if !role.Valid() {
		return "", domain.Invite{}, fmt.Errorf("%w: role must be admin or member", ErrInvalidInput)
	}
	raw, hash, err := NewToken()
	if err != nil {
		return "", domain.Invite{}, err
	}
	inv := domain.Invite{
		ID: NewID(), HouseholdID: p.HouseholdID, TokenHash: hash, Role: role,
		CreatedBy: p.UserID, ExpiresAt: s.now().Add(s.cfg.InviteTTL),
	}
	if err := s.st.CreateInvite(ctx, inv); err != nil {
		return "", domain.Invite{}, err
	}
	s.audit(ctx, p.HouseholdID, p.UserID, "invite_created", "role="+string(role))
	return raw, inv, nil
}

func (s *Service) ListInvites(ctx context.Context, p Principal) ([]domain.Invite, error) {
	if err := requireAdmin(p); err != nil {
		return nil, err
	}
	return s.st.ListPendingInvites(ctx, p.HouseholdID, s.now())
}

func (s *Service) RevokeInvite(ctx context.Context, p Principal, id string) error {
	if err := requireAdmin(p); err != nil {
		return err
	}
	if err := s.st.RevokeInvite(ctx, p.HouseholdID, id); err != nil {
		return err
	}
	s.audit(ctx, p.HouseholdID, p.UserID, "invite_revoked", "")
	return nil
}

func (s *Service) usableInvite(ctx context.Context, rawToken string) (domain.Invite, error) {
	inv, err := s.st.InviteByTokenHash(ctx, HashToken(rawToken))
	if errors.Is(err, store.ErrNotFound) {
		return domain.Invite{}, ErrInviteInvalid
	}
	if err != nil {
		return domain.Invite{}, err
	}
	if inv.UsedAt != nil || !s.now().Before(inv.ExpiresAt) {
		return domain.Invite{}, ErrInviteInvalid
	}
	return inv, nil
}

func (s *Service) InviteInfo(ctx context.Context, rawToken string) (InviteInfo, error) {
	inv, err := s.usableInvite(ctx, rawToken)
	if err != nil {
		return InviteInfo{}, err
	}
	hh, err := s.st.HouseholdByID(ctx, inv.HouseholdID)
	if err != nil {
		return InviteInfo{}, err
	}
	return InviteInfo{HouseholdName: hh.Name, Role: inv.Role, ExpiresAt: inv.ExpiresAt}, nil
}

func (s *Service) AcceptInvite(ctx context.Context, rawToken string, in AcceptInput) (SessionGrant, error) {
	login := normalizeLogin(in.Login)
	if err := validateProfile(login, in.DisplayName); err != nil {
		return SessionGrant{}, err
	}
	if err := ValidatePassword(in.Password); err != nil {
		return SessionGrant{}, err
	}
	inv, err := s.usableInvite(ctx, rawToken)
	if err != nil {
		return SessionGrant{}, err
	}
	hash, err := s.hashPassword(ctx, in.Password)
	if err != nil {
		return SessionGrant{}, err
	}
	now := s.now()
	u := domain.User{ID: NewID(), Login: login, PasswordHash: hash, DisplayName: strings.TrimSpace(in.DisplayName), CreatedAt: now}
	hid, err := s.st.AcceptInvite(ctx, inv.ID, u, now)
	switch {
	case errors.Is(err, store.ErrInviteUnusable):
		return SessionGrant{}, ErrInviteInvalid
	case errors.Is(err, store.ErrConflict):
		return SessionGrant{}, ErrLoginTaken
	case err != nil:
		return SessionGrant{}, err
	}
	s.audit(ctx, hid, u.ID, "invite_accepted", "role="+string(inv.Role))
	return s.startSession(ctx, u.ID)
}

func (s *Service) Members(ctx context.Context, p Principal) ([]domain.Member, error) {
	return s.st.ListMembers(ctx, p.HouseholdID)
}

// argonSlots bounds concurrent argon2 computations (each uses tens of MiB).
func argonSlots() int { return min(max(runtime.NumCPU(), 1), 4) }

// acquire takes an argon2 slot, honoring ctx. Callers must not hold it during DB work.
func (s *Service) acquire(ctx context.Context) error {
	select {
	case s.sem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Service) release() { <-s.sem }

func (s *Service) hashPassword(ctx context.Context, password string) (string, error) {
	if err := s.acquire(ctx); err != nil {
		return "", err
	}
	defer s.release()
	return s.hash(password)
}

func (s *Service) verifyPassword(ctx context.Context, password, encoded string) (bool, error) {
	if err := s.acquire(ctx); err != nil {
		return false, err
	}
	defer s.release()
	return s.verify(password, encoded)
}

var ErrLastAdmin = errors.New("auth: last admin")

// householdName trims the name and checks its length (1 to 100 characters).
func householdName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if n := utf8.RuneCountInString(name); n < 1 || n > 100 {
		return "", fmt.Errorf("%w: household name must be 1 to 100 characters", ErrInvalidInput)
	}
	return name, nil
}

// RenameHousehold changes the household's name; only an administrator may do it.
func (s *Service) RenameHousehold(ctx context.Context, p Principal, raw string) (string, error) {
	if err := requireAdmin(p); err != nil {
		return "", err
	}
	name, err := householdName(raw)
	if err != nil {
		return "", err
	}
	if err := s.st.SetHouseholdName(ctx, p.HouseholdID, name); err != nil {
		return "", err
	}
	return name, nil
}

func (s *Service) ChangeRole(ctx context.Context, p Principal, userID string, role domain.Role) error {
	if err := requireAdmin(p); err != nil {
		return err
	}
	if !role.Valid() {
		return fmt.Errorf("%w: unknown role", ErrInvalidInput)
	}
	if err := s.st.SetRole(ctx, p.HouseholdID, userID, role); err != nil {
		if errors.Is(err, store.ErrLastAdmin) {
			return ErrLastAdmin
		}
		return err
	}
	s.audit(ctx, p.HouseholdID, p.UserID, "role_changed", "user="+userID+" role="+string(role))
	return nil
}

func (s *Service) RemoveMember(ctx context.Context, p Principal, userID string) error {
	if err := requireAdmin(p); err != nil {
		return err
	}
	if err := s.st.RemoveMember(ctx, p.HouseholdID, userID); err != nil {
		if errors.Is(err, store.ErrLastAdmin) {
			return ErrLastAdmin
		}
		return err
	}
	s.audit(ctx, p.HouseholdID, p.UserID, "member_removed", "user="+userID)
	return nil
}

func (s *Service) registerTTL() time.Duration {
	if s.cfg.RegisterTTL > 0 {
		return s.cfg.RegisterTTL
	}
	return 24 * time.Hour
}

func (s *Service) resetTTL() time.Duration {
	if s.cfg.ResetTTL > 0 {
		return s.cfg.ResetTTL
	}
	return time.Hour
}

// Register creates a pending registration and sends a verification email when registration is open.
// For existing accounts or active pending registrations it still returns nil (anti-enumeration).
func (s *Service) Register(ctx context.Context, in SetupInput, baseURL string) error {
	if !s.cfg.RegistrationOpen {
		return ErrRegistrationClosed
	}
	if s.cfg.Mailer == nil {
		return ErrEmailUnavailable
	}
	login := normalizeLogin(in.Login)
	if err := validateProfile(login, in.DisplayName); err != nil {
		return err
	}
	name, err := householdName(in.HouseholdName)
	if err != nil {
		return err
	}
	if err := ValidatePassword(in.Password); err != nil {
		return err
	}

	u, err := s.st.UserByLogin(ctx, login)
	if err == nil {
		subj, body := mail.DuplicateAlertMessage(u.Login)
		if sendErr := s.cfg.Mailer.Send(ctx, u.Login, subj, body); sendErr != nil {
			s.log.Warn("send duplicate registration alert failed", "userId", u.ID, "err", sendErr)
			s.audit(ctx, "", u.ID, domain.AuditEmailSendFailed, "kind=register_duplicate,login="+u.Login)
		}
		return nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return err
	}

	hash, err := s.hashPassword(ctx, in.Password)
	if err != nil {
		return err
	}
	raw, tokenHash, err := NewToken()
	if err != nil {
		return err
	}
	now := s.now()
	pending := domain.PendingRegistration{
		Login:         login,
		PasswordHash:  hash,
		HouseholdName: name,
		DisplayName:   strings.TrimSpace(in.DisplayName),
		TokenHash:     tokenHash,
		ExpiresAt:     now.Add(s.registerTTL()),
		CreatedAt:     now,
	}
	if err := s.st.CreatePendingRegistration(ctx, pending, now); err != nil {
		if errors.Is(err, store.ErrConflict) {
			return nil // active pending registration exists; silently suppress duplicate email
		}
		return err
	}
	s.audit(ctx, "", "", domain.AuditRegisterRequested, "login="+login)

	subj, body := mail.VerificationMessage(baseURL, raw)
	if sendErr := s.cfg.Mailer.Send(ctx, login, subj, body); sendErr != nil {
		s.log.Warn("send verification email failed", "login", login, "err", sendErr)
		s.audit(ctx, "", "", domain.AuditEmailSendFailed, "kind=register,login="+login)
	}
	return nil
}

// VerifyRegistration consumes a verification token, creates the household + admin + session.
func (s *Service) VerifyRegistration(ctx context.Context, rawToken string) (SessionGrant, Principal, error) {
	if strings.TrimSpace(rawToken) == "" {
		return SessionGrant{}, Principal{}, ErrRegisterTokenInvalid
	}
	hid, uid := NewID(), NewID()
	p, err := s.st.CompleteRegistration(ctx, HashToken(rawToken), hid, uid, s.now())
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			return SessionGrant{}, Principal{}, ErrRegisterTokenInvalid
		case errors.Is(err, store.ErrConflict):
			return SessionGrant{}, Principal{}, ErrLoginTaken
		default:
			return SessionGrant{}, Principal{}, err
		}
	}
	s.audit(ctx, hid, uid, domain.AuditRegisterCompleted, "login="+p.Login)
	g, err := s.startSession(ctx, uid)
	if err != nil {
		return SessionGrant{}, Principal{}, err
	}
	return g, Principal{
		UserID:        uid,
		Login:         p.Login,
		DisplayName:   p.DisplayName,
		HouseholdID:   hid,
		HouseholdName: p.HouseholdName,
		CSRFToken:     g.CSRFToken,
		Role:          domain.RoleAdmin,
	}, nil
}

// ChangePassword updates the authenticated user's password without invalidating existing sessions.
func (s *Service) ChangePassword(ctx context.Context, p Principal, currentPassword, newPassword string) error {
	if err := ValidatePassword(newPassword); err != nil {
		return err
	}
	if _, err := s.verifyCurrentPassword(ctx, p.UserID, currentPassword); err != nil {
		return err
	}
	newHash, err := s.hashPassword(ctx, newPassword)
	if err != nil {
		return err
	}
	if err := s.st.SetUserPassword(ctx, p.UserID, newHash); err != nil {
		return err
	}
	s.audit(ctx, p.HouseholdID, p.UserID, domain.AuditPasswordChanged, "")
	return nil
}

// DeleteAccount verifies the caller's password and permanently deletes their account
// using the same last-admin guard and plan/task cleanup as RemoveMember.
func (s *Service) DeleteAccount(ctx context.Context, p Principal, password string) error {
	u, err := s.verifyCurrentPassword(ctx, p.UserID, password)
	if err != nil {
		return err
	}
	if err := s.st.DeleteAccount(ctx, p.HouseholdID, p.UserID); err != nil {
		if errors.Is(err, store.ErrLastAdmin) {
			return ErrLastAdmin
		}
		return err
	}
	s.audit(ctx, p.HouseholdID, p.UserID, domain.AuditAccountDeleted, "login="+u.Login)
	return nil
}

func (s *Service) verifyCurrentPassword(ctx context.Context, userID, password string) (domain.User, error) {
	u, err := s.st.UserByID(ctx, userID)
	if err != nil {
		return domain.User{}, err
	}
	ok := false
	if utf8.RuneCountInString(password) <= MaxPasswordLen {
		match, verr := s.verifyPassword(ctx, password, u.PasswordHash)
		if verr != nil && ctx.Err() != nil {
			return domain.User{}, ctx.Err()
		}
		ok = verr == nil && match
	}
	if !ok {
		return domain.User{}, ErrWrongPassword
	}
	return u, nil
}

// ForgotPassword creates a password reset token and emails it when the login exists.
// Always returns nil when SMTP is configured (anti-enumeration).
func (s *Service) ForgotPassword(ctx context.Context, rawLogin, baseURL string) error {
	if s.cfg.Mailer == nil {
		return ErrEmailUnavailable
	}
	login := normalizeLogin(rawLogin)
	if login == "" || utf8.RuneCountInString(login) > 64 {
		return nil
	}
	u, err := s.st.UserByLogin(ctx, login)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	raw, hash, err := NewToken()
	if err != nil {
		return err
	}
	now := s.now()
	if err := s.st.CreatePasswordReset(ctx, domain.PasswordReset{
		ID:        NewID(),
		UserID:    u.ID,
		TokenHash: hash,
		ExpiresAt: now.Add(s.resetTTL()),
	}); err != nil {
		return err
	}
	s.audit(ctx, "", u.ID, domain.AuditResetRequested, "login="+u.Login)

	subj, body := mail.ResetMessage(baseURL, raw)
	if sendErr := s.cfg.Mailer.Send(ctx, u.Login, subj, body); sendErr != nil {
		s.log.Warn("send reset email failed", "userId", u.ID, "err", sendErr)
		s.audit(ctx, "", u.ID, domain.AuditEmailSendFailed, "kind=reset,login="+u.Login)
	}
	return nil
}

// ResetPassword consumes a reset token, sets the new password, and invalidates all user sessions.
func (s *Service) ResetPassword(ctx context.Context, rawToken, newPassword string) error {
	if err := ValidatePassword(newPassword); err != nil {
		return err
	}
	if strings.TrimSpace(rawToken) == "" {
		return ErrResetTokenInvalid
	}
	newHash, err := s.hashPassword(ctx, newPassword)
	if err != nil {
		return err
	}
	uid, err := s.st.CompletePasswordReset(ctx, HashToken(rawToken), newHash, s.now())
	if errors.Is(err, store.ErrNotFound) {
		return ErrResetTokenInvalid
	}
	if err != nil {
		return err
	}
	s.audit(ctx, "", uid, domain.AuditResetCompleted, "")
	return nil
}
