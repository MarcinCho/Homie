package assistant

import (
	"context"
	"errors"
	"testing"

	"mealplan/internal/domain"
)

// fakeAuditor rejestruje zdarzenia, żeby testy mogły sprawdzić audyt zmiany sekretu.
type fakeAuditor struct {
	events []domain.AuditEvent
	err    error
}

func (f *fakeAuditor) InsertAudit(_ context.Context, e domain.AuditEvent) error {
	f.events = append(f.events, e)
	return f.err
}

func (f *fakeAuditor) types() []string {
	out := make([]string, 0, len(f.events))
	for _, e := range f.events {
		out = append(out, e.Type+"|"+e.Details)
	}
	return out
}

func TestConfigureAuditsSecretChange(t *testing.T) {
	ctx := context.Background()
	repo := newFakeRepo()
	aud := &fakeAuditor{}
	s := NewService(repo, serviceProducts, &fakeClient{})
	s.SetAudit(aud)

	key := testKey
	if err := s.Configure(ctx, admin, &key, ""); err != nil {
		t.Fatal(err)
	}
	// Ustawienie klucza: secret_changed z akcją set, bez treści klucza.
	if len(aud.events) != 1 {
		t.Fatalf("set: events = %v", aud.types())
	}
	e := aud.events[0]
	if e.Type != domain.AuditSecretChanged || e.Details != "action=set" || e.HouseholdID != "h1" {
		t.Fatalf("set event: %+v", e)
	}

	// Zmiana tylko modelu (nil key): bez zdarzenia.
	before := len(aud.events)
	if err := s.Configure(ctx, admin, nil, "vendor/m"); err != nil {
		t.Fatal(err)
	}
	if len(aud.events) != before {
		t.Fatalf("nil key must not audit: %v", aud.types())
	}

	// Usunięcie klucza (pusta wartość): secret_changed z akcją removed.
	empty := ""
	if err := s.Configure(ctx, admin, &empty, ""); err != nil {
		t.Fatal(err)
	}
	if len(aud.events) != before+1 {
		t.Fatalf("remove: events = %v", aud.types())
	}
	if e := aud.events[len(aud.events)-1]; e.Type != domain.AuditSecretChanged || e.Details != "action=removed" {
		t.Fatalf("remove event: %+v", e)
	}
}

// Porażka audytu nie wycofuje zmiany konfiguracji.
func TestConfigureAuditFailureDoesNotBlock(t *testing.T) {
	ctx := context.Background()
	repo := newFakeRepo()
	aud := &fakeAuditor{err: errors.New("audit down")}
	s := NewService(repo, serviceProducts, &fakeClient{})
	s.SetAudit(aud)
	key := testKey
	if err := s.Configure(ctx, admin, &key, ""); err != nil {
		t.Fatalf("configure: %v", err)
	}
	if k, _, _ := repo.AssistantSettings(ctx, "h1"); k != testKey {
		t.Fatalf("key not saved: %q", k)
	}
}

// Bez podłączonego audytu (nil) Configure działa jak dotąd.
func TestConfigureWithoutAuditor(t *testing.T) {
	ctx := context.Background()
	repo := newFakeRepo()
	s := NewService(repo, serviceProducts, &fakeClient{})
	key := testKey
	if err := s.Configure(ctx, admin, &key, ""); err != nil {
		t.Fatal(err)
	}
}
