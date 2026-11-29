package reminders_test

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"mealplan/internal/auth"
	"mealplan/internal/domain"
	"mealplan/internal/reminders"
	"mealplan/internal/store"
	"mealplan/internal/store/storetest"
)

func TestBuildDigestFullAndEmpty(t *testing.T) {
	// Empty day must return empty strings so nothing is sent.
	title, body := reminders.BuildDigest(domain.ReminderDigestData{}, "2026-11-29")
	if title != "" || body != "" {
		t.Fatalf("expected empty digest for empty day, got title=%q body=%q", title, body)
	}

	data := domain.ReminderDigestData{
		Meals: []domain.CalendarMeal{
			{ID: "m1", Date: "2026-11-29", Slot: domain.SlotBreakfast, Title: "Owsianka", CookName: "Anna"},
			{ID: "m2", Date: "2026-11-29", Slot: domain.SlotDinner, Title: "Makaron"},
		},
		TasksDueToday: []domain.CalendarTask{
			{ID: "t1", Title: "Wynieść śmieci", AssigneeName: "Jan"},
		},
		OverdueTasksCount: 2,
		PaymentsDueToday: []domain.CalendarPayment{
			{ID: "p1", Title: "Czynsz", AmountCents: 250000},
		},
		OverduePaymentsCents: 14550,
		ExpiringDocuments: []domain.CalendarDocument{
			{ID: "d1", Title: "Polisa OC", ValidUntil: "2026-12-04"},
		},
		ExpiringWarranties: []domain.CalendarAsset{
			{ID: "a1", Name: "Pralka Bosch", WarrantyUntil: "2026-12-05"},
		},
	}

	title, body = reminders.BuildDigest(data, "2026-11-29")
	if title != "Homie — przegląd dnia (2026-11-29)" {
		t.Fatalf("unexpected title: %q", title)
	}
	want := strings.Join([]string{
		"Posiłki:",
		"- Śniadanie: Owsianka (gotuje: Anna)",
		"- Kolacja: Makaron",
		"Zadania na dziś:",
		"- Wynieść śmieci (Jan)",
		"Zaległe zadania: 2",
		"Płatności na dziś:",
		"- Czynsz (2500,00 PLN)",
		"Zaległe płatności: 145,50 PLN",
		"Wygasające dokumenty (7 dni):",
		"- Polisa OC (do 2026-12-04)",
		"Gwarancje (7 dni):",
		"- Pralka Bosch (do 2026-12-05)",
	}, "\n")
	if body != want {
		t.Fatalf("unexpected body:\ngot:\n%s\nwant:\n%s", body, want)
	}
}

func TestBuildDigestOnlyOverdue(t *testing.T) {
	title, body := reminders.BuildDigest(domain.ReminderDigestData{
		OverdueTasksCount:    1,
		OverduePaymentsCents: 5000,
	}, "2026-11-29")
	if title == "" || !strings.Contains(body, "Zaległe zadania: 1") || !strings.Contains(body, "Zaległe płatności: 50,00 PLN") {
		t.Fatalf("unexpected overdue-only digest: title=%q body=%q", title, body)
	}
}

type recordedReq struct {
	URL     string
	Headers http.Header
	Body    []byte
}

type mockPushClient struct {
	mu       sync.Mutex
	statuses map[string]int
	reqs     []recordedReq
}

func (m *mockPushClient) Do(req *http.Request) (*http.Response, error) {
	body, _ := io.ReadAll(req.Body)
	m.mu.Lock()
	m.reqs = append(m.reqs, recordedReq{
		URL:     req.URL.String(),
		Headers: req.Header.Clone(),
		Body:    body,
	})
	status, ok := m.statuses[req.URL.String()]
	m.mu.Unlock()
	if !ok {
		status = http.StatusCreated
	}
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(bytes.NewReader(nil)),
		Header:     make(http.Header),
	}, nil
}

func generateTestSubKeys(t *testing.T) (p256dh, authKey string) {
	t.Helper()
	priv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	authBytes := make([]byte, 16)
	if _, err := rand.Read(authBytes); err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes()),
		base64.RawURLEncoding.EncodeToString(authBytes)
}

func setupTestEnv(t *testing.T, now time.Time) (*store.Store, *reminders.Service, *mockPushClient) {
	t.Helper()
	st := store.New(storetest.Open(t))
	ctx := context.Background()
	if err := st.CreateHouseholdWithAdmin(ctx,
		domain.Household{ID: "h1", Name: "Dom", CreatedAt: now},
		domain.User{ID: "u1", Login: "ala", PasswordHash: "hash", DisplayName: "Ala", CreatedAt: now},
		false,
	); err != nil {
		t.Fatal(err)
	}
	mc := &mockPushClient{statuses: make(map[string]int)}
	svc := reminders.New(st, func() time.Time { return now }, slog.New(slog.NewTextHandler(io.Discard, nil))).WithHTTPClient(mc)
	return st, svc, mc
}

func TestSendNotificationEncryptionAndDeadSubCleanup(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 11, 29, 8, 0, 0, 0, time.Local)
	st, svc, mc := setupTestEnv(t, now)

	p256, authKey := generateTestSubKeys(t)
	p := auth.Principal{UserID: "u1", HouseholdID: "h1", Role: domain.RoleAdmin}

	if err := svc.Subscribe(ctx, p, "https://push.example/ok", p256, authKey); err != nil {
		t.Fatalf("subscribe ok: %v", err)
	}
	if err := svc.Subscribe(ctx, p, "https://push.example/gone", p256, authKey); err != nil {
		t.Fatalf("subscribe gone: %v", err)
	}
	mc.statuses["https://push.example/ok"] = http.StatusCreated
	mc.statuses["https://push.example/gone"] = http.StatusGone

	keys, err := svc.EnsureVAPIDKeys(ctx)
	if err != nil {
		t.Fatal(err)
	}
	subs, err := st.ListPushSubscriptions(ctx, "u1")
	if err != nil || len(subs) != 2 {
		t.Fatalf("list subs: len=%d err=%v", len(subs), err)
	}

	var okSub, goneSub domain.PushSubscription
	for _, s := range subs {
		if s.Endpoint == "https://push.example/ok" {
			okSub = s
		} else {
			goneSub = s
		}
	}

	removed, err := svc.SendNotification(ctx, okSub, keys, "Tytuł", "Sekretna treść dnia")
	if err != nil || removed {
		t.Fatalf("send ok: removed=%v err=%v", removed, err)
	}
	removed, err = svc.SendNotification(ctx, goneSub, keys, "Tytuł", "Sekretna treść dnia")
	if err != nil || !removed {
		t.Fatalf("send gone: removed=%v err=%v", removed, err)
	}

	// Verify 410 subscription was removed from store.
	remaining, err := st.ListPushSubscriptions(ctx, "u1")
	if err != nil || len(remaining) != 1 || remaining[0].Endpoint != "https://push.example/ok" {
		t.Fatalf("expected only ok sub remaining, got %+v (err=%v)", remaining, err)
	}

	// Verify encrypted request structure (RFC 8291 aes128gcm + RFC 8292 VAPID).
	if len(mc.reqs) != 2 {
		t.Fatalf("expected 2 HTTP requests, got %d", len(mc.reqs))
	}
	req := mc.reqs[0]
	if req.Headers.Get("Content-Encoding") != "aes128gcm" {
		t.Fatalf("missing Content-Encoding aes128gcm: %q", req.Headers.Get("Content-Encoding"))
	}
	if !strings.HasPrefix(req.Headers.Get("Authorization"), "vapid t=") {
		t.Fatalf("missing VAPID Authorization header: %q", req.Headers.Get("Authorization"))
	}
	if req.Headers.Get("TTL") == "" {
		t.Fatalf("missing TTL header")
	}
	if len(req.Body) == 0 || bytes.Contains(req.Body, []byte("Sekretna treść dnia")) {
		t.Fatalf("payload must be encrypted, not plaintext")
	}
}

func TestSchedulerTickOncePerDayAndHourMatch(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 11, 29, 9, 15, 0, 0, time.Local)
	st, svc, mc := setupTestEnv(t, now)

	p := auth.Principal{UserID: "u1", HouseholdID: "h1", Role: domain.RoleAdmin}
	if _, err := svc.SaveSettings(ctx, p, true, 9); err != nil {
		t.Fatal(err)
	}
	p256, authKey := generateTestSubKeys(t)
	if err := svc.Subscribe(ctx, p, "https://push.example/device1", p256, authKey); err != nil {
		t.Fatal(err)
	}
	// Seed a task due today so digest is non-empty.
	if err := st.InsertTask(ctx, domain.Task{
		ID: "tk1", HouseholdID: "h1", Title: "Podlać kwiaty",
		DueDate: "2026-11-29", Priority: domain.TaskPriorityNormal,
		Category: domain.TaskCategoryChores, Status: domain.TaskStatusOpen,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	sc := reminders.NewScheduler(svc)

	// Wrong hour (8): nothing sent.
	sc.Tick(ctx, time.Date(2026, 11, 29, 8, 59, 0, 0, time.Local))
	if len(mc.reqs) != 0 {
		t.Fatalf("expected 0 requests at hour 8, got %d", len(mc.reqs))
	}

	// Matching hour (9): sent once.
	sc.Tick(ctx, now)
	if len(mc.reqs) != 1 {
		t.Fatalf("expected 1 request at hour 9, got %d", len(mc.reqs))
	}

	// Same day, same hour (9:16): must not re-send.
	sc.Tick(ctx, now.Add(time.Minute))
	if len(mc.reqs) != 1 {
		t.Fatalf("expected still 1 request on same day, got %d", len(mc.reqs))
	}

	// Next day at hour 9 (with an overdue task now): sends again.
	sc.Tick(ctx, now.AddDate(0, 0, 1))
	if len(mc.reqs) != 2 {
		t.Fatalf("expected 2 requests on next day, got %d", len(mc.reqs))
	}
}

// Jeden bardzo długi dzień nie może przekroczyć limitu payloadu Web Push (~4 KiB):
// przegląd jest przycinany bez rocinania znaków UTF-8 i kończy się wielokropkiem.
func TestBuildDigestTruncatesLongBodies(t *testing.T) {
	long := strings.Repeat("ą", 4000) // 8000 bajtów
	data := domain.ReminderDigestData{
		TasksDueToday: []domain.CalendarTask{{Title: long, AssigneeName: "Ala"}},
	}
	title, body := reminders.BuildDigest(data, "2026-11-29")
	if title == "" {
		t.Fatal("title expected")
	}
	if len(body) > 3503 { // 3500 bajtów + wielokropek (3 bajty UTF-8)
		t.Fatalf("body not truncated: %d bytes", len(body))
	}
	if !strings.HasSuffix(body, "…") {
		t.Fatal("ellipsis expected at the end of a truncated body")
	}
}
