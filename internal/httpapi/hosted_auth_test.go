package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"mealplan/internal/auth"
	"mealplan/internal/config"
	"mealplan/internal/httpapi"
	"mealplan/internal/store"
	"mealplan/internal/store/storetest"
)

type sentMail struct {
	to, subject, body string
}

type fakeMailer struct {
	sent []sentMail
}

func (m *fakeMailer) Send(_ context.Context, to, subject, body string) error {
	m.sent = append(m.sent, sentMail{to: to, subject: subject, body: body})
	return nil
}

func newHostedEnv(t *testing.T, open bool, m *fakeMailer) (http.Handler, *store.Store) {
	t.Helper()
	st := store.New(storetest.Open(t)).WithVault(testVault(t))
	clock := &fakeClock{t: time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)}
	acfg := auth.Config{
		SessionIdle:      time.Hour,
		SessionMax:       24 * time.Hour,
		InviteTTL:        72 * time.Hour,
		RegistrationOpen: open,
		Hasher:           cheap,
	}
	if m != nil {
		acfg.Mailer = m
	}
	svc, err := auth.NewService(st, acfg, clock.Now)
	if err != nil {
		t.Fatal(err)
	}
	regMode := config.RegistrationClosed
	if open {
		regMode = config.RegistrationOpen
	}
	cfg := config.Config{Mode: config.ModeHosted, Registration: regMode}
	srv := httpapi.New(svc, httpapi.Deps{}, cfg, http.NotFoundHandler(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	return srv.Handler(), st
}

func postJSON(h http.Handler, path string, body any, cookies []*http.Cookie, csrf string) *httptest.ResponseRecorder {
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "203.0.113.10:1234"
	for _, c := range cookies {
		req.AddCookie(c)
	}
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func extractToken(body, prefix string) string {
	idx := strings.Index(body, prefix)
	if idx < 0 {
		return ""
	}
	rest := body[idx+len(prefix):]
	if end := strings.IndexAny(rest, " \r\n"); end >= 0 {
		return rest[:end]
	}
	return rest
}

func TestHostedAuthHTTPFlow(t *testing.T) {
	// Closed registration -> 409 registration_closed
	closedH, _ := newHostedEnv(t, false, &fakeMailer{})
	rec := postJSON(closedH, "/api/v1/auth/register", map[string]string{
		"login": "a@example.com", "password": "strong-password-1", "householdName": "Dom", "displayName": "A",
	}, nil, "")
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "registration_closed") {
		t.Fatalf("closed register: %d %s", rec.Code, rec.Body)
	}

	// Open registration without SMTP -> 409 email_unavailable
	noMailH, _ := newHostedEnv(t, true, nil)
	rec = postJSON(noMailH, "/api/v1/auth/register", map[string]string{
		"login": "a@example.com", "password": "strong-password-1", "householdName": "Dom", "displayName": "A",
	}, nil, "")
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "email_unavailable") {
		t.Fatalf("no-mail register: %d %s", rec.Code, rec.Body)
	}

	// Open registration + SMTP
	mailer := &fakeMailer{}
	h, st := newHostedEnv(t, true, mailer)

	// Status advertises open registration, so the login page can show the sign-up link.
	statusReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/status", nil)
	statusRec := httptest.NewRecorder()
	h.ServeHTTP(statusRec, statusReq)
	var status struct {
		Registration string
	}
	decode(t, statusRec, &status)
	if status.Registration != "open" {
		t.Fatalf("status registration: %q", status.Registration)
	}

	rec = postJSON(h, "/api/v1/auth/register", map[string]string{
		"login":         "alice@example.com",
		"password":      "strong-password-1",
		"householdName": "Dom Alicji",
		"displayName":   "Alicja",
	}, nil, "")
	if rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), "verification_sent") {
		t.Fatalf("register: %d %s", rec.Code, rec.Body)
	}
	tok := extractToken(mailer.sent[0].body, "/register/")

	// Bad verify token -> 410 register_token_invalid
	rec = postJSON(h, "/api/v1/auth/verify", map[string]string{"token": "nope"}, nil, "")
	if rec.Code != http.StatusGone || !strings.Contains(rec.Body.String(), "register_token_invalid") {
		t.Fatalf("bad verify: %d %s", rec.Code, rec.Body)
	}

	// Valid verify -> 200 with Me + session cookies
	rec = postJSON(h, "/api/v1/auth/verify", map[string]string{"token": tok}, nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("verify: %d %s", rec.Code, rec.Body)
	}
	var me struct {
		User struct {
			Login string `json:"login"`
		} `json:"user"`
		Household struct {
			ID string `json:"id"`
		} `json:"household"`
		CSRFToken string `json:"csrfToken"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &me); err != nil {
		t.Fatal(err)
	}
	if me.User.Login != "alice@example.com" || me.CSRFToken == "" {
		t.Fatalf("unexpected verify body: %s", rec.Body)
	}
	cookies := rec.Result().Cookies()

	// GET /api/v1/me/account
	accReq := httptest.NewRequest(http.MethodGet, "/api/v1/me/account", nil)
	for _, c := range cookies {
		accReq.AddCookie(c)
	}
	accRec := httptest.NewRecorder()
	h.ServeHTTP(accRec, accReq)
	if accRec.Code != http.StatusOK {
		t.Fatalf("me/account: %d %s", accRec.Code, accRec.Body)
	}
	var acc struct {
		Login       string `json:"login"`
		DisplayName string `json:"displayName"`
		IsAdmin     bool   `json:"isAdmin"`
	}
	if err := json.Unmarshal(accRec.Body.Bytes(), &acc); err != nil {
		t.Fatal(err)
	}
	if acc.Login != "alice@example.com" || acc.DisplayName != "Alicja" || !acc.IsAdmin {
		t.Fatalf("unexpected me/account: %+v", acc)
	}

	// Wrong current password -> 403 invalid_credentials
	rec = postJSON(h, "/api/v1/auth/password", map[string]string{
		"currentPassword": "wrong-password-1",
		"newPassword":     "new-strong-password-1",
	}, cookies, me.CSRFToken)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "invalid_credentials") {
		t.Fatalf("wrong password: %d %s", rec.Code, rec.Body)
	}

	// Valid password change -> 204, session still works
	rec = postJSON(h, "/api/v1/auth/password", map[string]string{
		"currentPassword": "strong-password-1",
		"newPassword":     "new-strong-password-1",
	}, cookies, me.CSRFToken)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("change password: %d %s", rec.Code, rec.Body)
	}

	// Forgot password -> 202, then Reset -> 204 & kills sessions
	rec = postJSON(h, "/api/v1/auth/forgot", map[string]string{"login": "alice@example.com"}, nil, "")
	if rec.Code != http.StatusAccepted {
		t.Fatalf("forgot: %d %s", rec.Code, rec.Body)
	}
	resetTok := extractToken(mailer.sent[1].body, "/reset/")
	rec = postJSON(h, "/api/v1/auth/reset", map[string]string{"token": "bad", "newPassword": "another-strong-password"}, nil, "")
	if rec.Code != http.StatusGone || !strings.Contains(rec.Body.String(), "reset_token_invalid") {
		t.Fatalf("bad reset: %d %s", rec.Code, rec.Body)
	}
	rec = postJSON(h, "/api/v1/auth/reset", map[string]string{"token": resetTok, "newPassword": "another-strong-password"}, nil, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("reset: %d %s", rec.Code, rec.Body)
	}

	// Old session must now be 401
	accRec2 := httptest.NewRecorder()
	h.ServeHTTP(accRec2, accReq)
	if accRec2.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after reset, got %d", accRec2.Code)
	}

	// Login again, then disable household -> 403 household_disabled
	rec = postJSON(h, "/api/v1/auth/login", map[string]string{"login": "alice@example.com", "password": "another-strong-password"}, nil, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("login after reset: %d %s", rec.Code, rec.Body)
	}
	cookies2 := rec.Result().Cookies()
	if err := st.SetHouseholdDisabled(context.Background(), me.Household.ID, true); err != nil {
		t.Fatal(err)
	}
	disReq := httptest.NewRequest(http.MethodGet, "/api/v1/me/account", nil)
	for _, c := range cookies2 {
		disReq.AddCookie(c)
	}
	disRec := httptest.NewRecorder()
	h.ServeHTTP(disRec, disReq)
	if disRec.Code != http.StatusForbidden || !strings.Contains(disRec.Body.String(), "household_disabled") {
		t.Fatalf("expected 403 household_disabled, got %d %s", disRec.Code, disRec.Body)
	}
}

func TestHostedRateLimits(t *testing.T) {
	h, _ := newHostedEnv(t, true, &fakeMailer{})
	for i := 0; i < 11; i++ {
		rec := postJSON(h, "/api/v1/auth/register", map[string]string{
			"login": "u@example.com", "password": "strong-password-1", "householdName": "Dom", "displayName": "U",
		}, nil, "")
		if i < 10 && rec.Code != http.StatusAccepted {
			t.Fatalf("register %d: %d", i, rec.Code)
		}
		if i == 10 && rec.Code != http.StatusTooManyRequests {
			t.Fatalf("register 11th expected 429, got %d", rec.Code)
		}
	}
	for i := 0; i < 6; i++ {
		rec := postJSON(h, "/api/v1/auth/forgot", map[string]string{"login": "u@example.com"}, nil, "")
		if i < 5 && rec.Code != http.StatusAccepted {
			t.Fatalf("forgot %d: %d", i, rec.Code)
		}
		if i == 5 && rec.Code != http.StatusTooManyRequests {
			t.Fatalf("forgot 6th expected 429, got %d", rec.Code)
		}
	}
}

func TestDeleteAccountE2E(t *testing.T) {
	e := newEnv(t)
	admin := e.client(t)
	setup(t, admin)

	// Zaproś zwykłego członka.
	rec := admin.do("POST", "/api/v1/auth/invites", map[string]string{"role": "member"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create invite: %d %s", rec.Code, rec.Body)
	}
	var inv struct {
		Token string `json:"token"`
	}
	decode(t, rec, &inv)

	member := e.client(t)
	if rec := member.do("POST", "/api/v1/auth/invitations/"+inv.Token+"/accept", map[string]string{
		"login": "member1", "password": pw, "displayName": "Member 1",
	}); rec.Code != http.StatusNoContent {
		t.Fatalf("accept invite: %d %s", rec.Code, rec.Body)
	}
	member.useCSRF()

	// Pobierz ID członka i przypisz mu zadanie oraz wpis w planie.
	var members []struct {
		ID    string `json:"id"`
		Login string `json:"login"`
	}
	decode(t, admin.do("GET", "/api/v1/household/members", nil), &members)
	var memberID string
	for _, m := range members {
		if m.Login == "member1" {
			memberID = m.ID
		}
	}
	if memberID == "" {
		t.Fatal("member1 not found")
	}

	// Zadanie przypisane do member1
	rec = admin.do("POST", "/api/v1/tasks", map[string]any{
		"title": "Odkurzanie", "category": "chores", "priority": "normal", "assigneeId": memberID,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create task: %d %s", rec.Code, rec.Body)
	}
	var createdTask struct {
		ID string `json:"id"`
	}
	decode(t, rec, &createdTask)

	// Wpis w planie z cookUserId = member1
	rec = admin.do("POST", "/api/v1/plan/2026-11-02/entries", map[string]any{
		"date": "2026-11-02", "slot": "lunch", "freeText": "Zupa", "servings": 2, "cookUserId": memberID,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create plan entry: %d %s", rec.Code, rec.Body)
	}

	// Ostatni administrator -> 409 last_admin
	if rec := admin.do("DELETE", "/api/v1/auth/account", map[string]string{"password": pw}); rec.Code != http.StatusConflict || errCode(t, rec) != "last_admin" {
		t.Fatalf("last admin delete: %d %s", rec.Code, rec.Body)
	}

	// Złe hasło -> 403 invalid_credentials
	if rec := member.do("DELETE", "/api/v1/auth/account", map[string]string{"password": "wrong-password-1"}); rec.Code != http.StatusForbidden || errCode(t, rec) != "invalid_credentials" {
		t.Fatalf("wrong password delete: %d %s", rec.Code, rec.Body)
	}

	// Poprawne hasło członka -> 204, ciasteczka sesji wygaszone
	rec = member.do("DELETE", "/api/v1/auth/account", map[string]string{"password": pw})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("member delete account: %d %s", rec.Code, rec.Body)
	}
	// Sesja martwa (401)
	if rec := member.do("GET", "/api/v1/auth/me", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on deleted session, got %d", rec.Code)
	}
	// Ponowne logowanie nie działa (401)
	if rec := member.do("POST", "/api/v1/auth/login", map[string]string{"login": "member1", "password": pw}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on deleted login, got %d", rec.Code)
	}

	// assignee_id i cook_user_id wyczyszczone
	var taskOut struct {
		AssigneeID *string `json:"assigneeId"`
	}
	decode(t, admin.do("GET", "/api/v1/tasks/"+createdTask.ID, nil), &taskOut)
	if taskOut.AssigneeID != nil {
		t.Fatalf("task assigneeId should be nil after account deletion, got %v", *taskOut.AssigneeID)
	}
	var week struct {
		Entries []struct {
			CookUserID *string `json:"cookUserId"`
		} `json:"entries"`
	}
	decode(t, admin.do("GET", "/api/v1/plan/2026-11-02", nil), &week)
	if len(week.Entries) != 1 || week.Entries[0].CookUserID != nil {
		t.Fatalf("plan entry cookUserId should be nil after account deletion: %+v", week.Entries)
	}
}
