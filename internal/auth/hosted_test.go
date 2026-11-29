package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"mealplan/internal/domain"
	"mealplan/internal/store"
	"mealplan/internal/store/storetest"
)

type sentMail struct {
	to, subject, body string
}

type fakeMailer struct {
	sent []sentMail
	err  error
}

func (m *fakeMailer) Send(_ context.Context, to, subject, body string) error {
	if m.err != nil {
		return m.err
	}
	m.sent = append(m.sent, sentMail{to: to, subject: subject, body: body})
	return nil
}

func newHostedTestService(t *testing.T, open bool, m *fakeMailer) (*Service, *store.Store, *fakeClock) {
	t.Helper()
	st := store.New(storetest.Open(t))
	clock := &fakeClock{t: time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)}
	cfg := Config{
		SessionIdle:      time.Hour,
		SessionMax:       24 * time.Hour,
		InviteTTL:        72 * time.Hour,
		RegisterTTL:      24 * time.Hour,
		ResetTTL:         time.Hour,
		RegistrationOpen: open,
		Hasher:           cheap,
	}
	if m != nil {
		cfg.Mailer = m
	}
	svc, err := NewService(st, cfg, clock.Now)
	if err != nil {
		t.Fatal(err)
	}
	return svc, st, clock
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

func TestRegisterAndVerifyFlow(t *testing.T) {
	mailer := &fakeMailer{}
	svc, st, clock := newHostedTestService(t, true, mailer)
	ctx := context.Background()

	// 1. Register new user
	in := SetupInput{
		Login:         "alice@example.com",
		Password:      goodPassword,
		HouseholdName: "Dom Alicji",
		DisplayName:   "Alicja",
	}
	if err := svc.Register(ctx, in, "https://homie.test"); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if len(mailer.sent) != 1 || mailer.sent[0].to != "alice@example.com" {
		t.Fatalf("expected 1 verification mail, got %+v", mailer.sent)
	}
	tok := extractToken(mailer.sent[0].body, "/register/")
	if tok == "" {
		t.Fatalf("missing /register/ token in body: %s", mailer.sent[0].body)
	}

	// 2. Unverified user cannot log in
	if _, err := svc.Login(ctx, "alice@example.com", goodPassword, "10.0.0.1"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("unverified login: %v", err)
	}

	// 3. Duplicate active pending registration suppresses second email
	if err := svc.Register(ctx, in, "https://homie.test"); err != nil {
		t.Fatalf("duplicate pending Register: %v", err)
	}
	if len(mailer.sent) != 1 {
		t.Fatalf("expected duplicate pending to suppress email, got %d", len(mailer.sent))
	}

	// 4. Verify creates household, admin, and session
	g, p, err := svc.VerifyRegistration(ctx, tok)
	if err != nil {
		t.Fatalf("VerifyRegistration: %v", err)
	}
	if p.Login != "alice@example.com" || p.HouseholdName != "Dom Alicji" || p.Role != domain.RoleAdmin || g.Token == "" {
		t.Fatalf("unexpected verify result: grant=%+v principal=%+v", g, p)
	}

	// 5. Token is single-use
	if _, _, err := svc.VerifyRegistration(ctx, tok); !errors.Is(err, ErrRegisterTokenInvalid) {
		t.Fatalf("reused token: %v", err)
	}

	// 6. Registering an existing account sends duplicate alert email
	if err := svc.Register(ctx, in, "https://homie.test"); err != nil {
		t.Fatalf("existing user Register: %v", err)
	}
	if len(mailer.sent) != 2 || !strings.Contains(strings.ToLower(mailer.sent[1].body), "ktoś próbował założyć konto") {
		t.Fatalf("expected duplicate alert mail, got %+v", mailer.sent)
	}

	// 7. Expired token rejected
	if err := svc.Register(ctx, SetupInput{Login: "bob@example.com", Password: goodPassword, HouseholdName: "Dom Boba", DisplayName: "Bob"}, ""); err != nil {
		t.Fatalf("Register bob: %v", err)
	}
	tokBob := extractToken(mailer.sent[2].body, "/register/")
	clock.Advance(25 * time.Hour)
	if _, _, err := svc.VerifyRegistration(ctx, tokBob); !errors.Is(err, ErrRegisterTokenInvalid) {
		t.Fatalf("expired token: %v", err)
	}

	// 8. Closed / no-mailer checks
	closedSvc, _, _ := newHostedTestService(t, false, mailer)
	if err := closedSvc.Register(ctx, in, ""); !errors.Is(err, ErrRegistrationClosed) {
		t.Fatalf("closed register: %v", err)
	}
	noMailSvc, _, _ := newHostedTestService(t, true, nil)
	if err := noMailSvc.Register(ctx, in, ""); !errors.Is(err, ErrEmailUnavailable) {
		t.Fatalf("no-mailer register: %v", err)
	}
	_ = st
}

func TestPasswordChangeAndReset(t *testing.T) {
	mailer := &fakeMailer{}
	svc, _, clock := newHostedTestService(t, true, mailer)
	ctx := context.Background()

	g := setupAdmin(t, svc)
	p, err := svc.Authenticate(ctx, g.Token)
	if err != nil {
		t.Fatal(err)
	}

	// Wrong current password -> ErrWrongPassword
	if err := svc.ChangePassword(ctx, p, "wrong-current-pass", "new-strong-password-1"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("wrong current password: %v", err)
	}

	// Valid change keeps existing session alive
	newPass := "new-strong-password-1"
	if err := svc.ChangePassword(ctx, p, goodPassword, newPass); err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	if _, err := svc.Authenticate(ctx, g.Token); err != nil {
		t.Fatalf("session should remain valid after ChangePassword: %v", err)
	}

	// ForgotPassword for unknown login returns nil without sending email
	if err := svc.ForgotPassword(ctx, "nobody@example.com", "https://homie.test"); err != nil {
		t.Fatalf("ForgotPassword unknown: %v", err)
	}
	if len(mailer.sent) != 0 {
		t.Fatalf("expected 0 emails for unknown login, got %d", len(mailer.sent))
	}

	// ForgotPassword for known login sends reset email
	if err := svc.ForgotPassword(ctx, "marc", "https://homie.test"); err != nil {
		t.Fatalf("ForgotPassword known: %v", err)
	}
	if len(mailer.sent) != 1 {
		t.Fatalf("expected 1 reset email, got %d", len(mailer.sent))
	}
	resetTok := extractToken(mailer.sent[0].body, "/reset/")
	if resetTok == "" {
		t.Fatalf("missing /reset/ token: %s", mailer.sent[0].body)
	}

	// ResetPassword updates password and kills all sessions
	resetPass := "reset-strong-password-2"
	if err := svc.ResetPassword(ctx, resetTok, resetPass); err != nil {
		t.Fatalf("ResetPassword: %v", err)
	}
	if _, err := svc.Authenticate(ctx, g.Token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("expected session killed after ResetPassword, got %v", err)
	}
	if _, err := svc.Login(ctx, "marc", resetPass, "10.0.0.1"); err != nil {
		t.Fatalf("login with reset password: %v", err)
	}
	// Token cannot be reused
	if err := svc.ResetPassword(ctx, resetTok, "another-strong-password"); !errors.Is(err, ErrResetTokenInvalid) {
		t.Fatalf("reused reset token: %v", err)
	}

	// Expired reset token rejected
	if err := svc.ForgotPassword(ctx, "marc", ""); err != nil {
		t.Fatal(err)
	}
	tok2 := extractToken(mailer.sent[1].body, "/reset/")
	clock.Advance(2 * time.Hour)
	if err := svc.ResetPassword(ctx, tok2, "another-strong-password"); !errors.Is(err, ErrResetTokenInvalid) {
		t.Fatalf("expired reset token: %v", err)
	}
}

func TestDisabledHouseholdRejectedInAuthenticate(t *testing.T) {
	svc, st, _ := newHostedTestService(t, false, nil)
	ctx := context.Background()
	g := setupAdmin(t, svc)
	p, err := svc.Authenticate(ctx, g.Token)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetHouseholdDisabled(ctx, p.HouseholdID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(ctx, g.Token); !errors.Is(err, ErrHouseholdDisabled) {
		t.Fatalf("expected ErrHouseholdDisabled, got %v", err)
	}
	if err := st.SetHouseholdDisabled(ctx, p.HouseholdID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(ctx, g.Token); err != nil {
		t.Fatalf("re-enabled household should authenticate: %v", err)
	}
}

func TestDeleteAccount(t *testing.T) {
	svc, st, _ := newHostedTestService(t, false, nil)
	ctx := context.Background()
	adminGrant := setupAdmin(t, svc)
	adminP, err := svc.Authenticate(ctx, adminGrant.Token)
	if err != nil {
		t.Fatal(err)
	}

	// Złe hasło -> ErrWrongPassword
	if err := svc.DeleteAccount(ctx, adminP, "wrong-password-1"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("expected ErrWrongPassword, got %v", err)
	}
	// Ostatni administrator -> ErrLastAdmin
	if err := svc.DeleteAccount(ctx, adminP, goodPassword); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("expected ErrLastAdmin, got %v", err)
	}

	// Zaproś zwykłego członka i usuń jego konto.
	inv, _, err := svc.CreateInvite(ctx, adminP, "member")
	if err != nil {
		t.Fatal(err)
	}
	memGrant, err := svc.AcceptInvite(ctx, inv, AcceptInput{
		Login: "member@example.com", Password: goodPassword, DisplayName: "Member",
	})
	if err != nil {
		t.Fatal(err)
	}
	memP, err := svc.Authenticate(ctx, memGrant.Token)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteAccount(ctx, memP, goodPassword); err != nil {
		t.Fatalf("member DeleteAccount: %v", err)
	}
	// Sesja martwa i logowanie nie działa.
	if _, err := svc.Authenticate(ctx, memGrant.Token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("expected ErrUnauthenticated after delete, got %v", err)
	}
	if _, err := svc.Login(ctx, "member@example.com", goodPassword, "10.0.0.1"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials after delete, got %v", err)
	}
	// Zdarzenie account_deleted zapisane z loginem w details. Rebind: testy biegają też na Postgresie.
	var details string
	q := st.DB().Rebind(`SELECT details FROM audit_event WHERE type = 'account_deleted' AND user_id = ?`)
	if err := st.DB().QueryRow(q, memP.UserID).Scan(&details); err != nil || !strings.Contains(details, "member@example.com") {
		t.Fatalf("account_deleted audit: details=%q err=%v", details, err)
	}
}
