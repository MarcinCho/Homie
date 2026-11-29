package store_test

import (
	"context"
	"crypto/sha256"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mealplan/internal/domain"
	"mealplan/internal/store"
	"mealplan/internal/store/storetest"
)

func TestOpenSQLiteSetsWALAndBusyTimeout(t *testing.T) {
	db, err := store.Open("sqlite", filepath.Join(t.TempDir(), "wal.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var mode string
	if err := db.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(mode, "wal") {
		t.Fatalf("expected journal_mode=wal, got %q", mode)
	}

	var busy int
	if err := db.QueryRow(`PRAGMA busy_timeout`).Scan(&busy); err != nil {
		t.Fatal(err)
	}
	if busy < 5000 {
		t.Fatalf("expected busy_timeout>=5000, got %d", busy)
	}
}

func TestAssistantSecretEncryptionAndLegacyUpgrade(t *testing.T) {
	ctx := context.Background()
	db := storetest.Open(t)
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)

	// Gospodarstwo tworzone bez sejfu: setup nie dotyka sekretów.
	plainStore := store.New(db)
	if err := plainStore.CreateHouseholdWithAdmin(ctx,
		domain.Household{ID: "h1", Name: "Dom", CreatedAt: now},
		domain.User{ID: "u1", Login: "a", PasswordHash: "secret-hash", DisplayName: "A", CreatedAt: now}, false); err != nil {
		t.Fatal(err)
	}

	// Jawny tekst sprzed szyfrowania (stan bazy po aktualizacji ze starej wersji).
	if _, err := db.Exec(`UPDATE household SET openrouter_key = 'sk-or-legacy', openrouter_model = 'openai/gpt-4o' WHERE id = 'h1'`); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("test-secret"))
	encStore := store.New(db).WithVault(testVault(t, 2)).WithSecretKey(sum[:])

	// Odczyt jawnego tekstu działa i podnosi zapis do enc:v2: (DEK gospodarstwa).
	k, m, err := encStore.AssistantSettings(ctx, "h1")
	if err != nil || k != "sk-or-legacy" || m != "openai/gpt-4o" {
		t.Fatalf("legacy fallback failed: k=%q m=%q err=%v", k, m, err)
	}
	var rawDB string
	if err := db.QueryRow(`SELECT openrouter_key FROM household WHERE id = 'h1'`).Scan(&rawDB); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(rawDB, "enc:v2:") || strings.Contains(rawDB, "sk-or-legacy") {
		t.Fatalf("expected upgraded value in DB, got %q", rawDB)
	}

	// Po podniesieniu stary klucz (HOMIE_SECRET_KEY) nie jest już potrzebny do odczytu.
	withoutLegacy := store.New(db).WithVault(testVault(t, 2))
	if k2, _, err := withoutLegacy.AssistantSettings(ctx, "h1"); err != nil || k2 != "sk-or-legacy" {
		t.Fatalf("read after upgrade: k=%q err=%v", k2, err)
	}

	// Zapis z sejfem szyfruje DEK-iem gospodarstwa (enc:v2:), odczyt odwija.
	if err := encStore.SetAssistantSettings(ctx, "h1", "sk-or-encrypted-9999", "anthropic/claude"); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT openrouter_key FROM household WHERE id = 'h1'`).Scan(&rawDB); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(rawDB, "enc:v2:") || strings.Contains(rawDB, "sk-or-encrypted-9999") {
		t.Fatalf("expected encrypted value in DB, got %q", rawDB)
	}
	k2, m2, err := encStore.AssistantSettings(ctx, "h1")
	if err != nil || k2 != "sk-or-encrypted-9999" || m2 != "anthropic/claude" {
		t.Fatalf("decrypt round-trip failed: k=%q m=%q err=%v", k2, m2, err)
	}

	// ListMembers must not expose password hashes.
	members, err := encStore.ListMembers(ctx, "h1")
	if err != nil || len(members) != 1 {
		t.Fatalf("members err=%v len=%d", err, len(members))
	}
	if members[0].User.PasswordHash != "" {
		t.Fatalf("expected empty PasswordHash in ListMembers, got %q", members[0].User.PasswordHash)
	}
}

func TestPurgeExpiredRemovesExpiredSessionsAndInvites(t *testing.T) {
	ctx := context.Background()
	db := storetest.Open(t)
	st := store.New(db)
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)

	if err := st.CreateHouseholdWithAdmin(ctx,
		domain.Household{ID: "h1", Name: "Dom", CreatedAt: now},
		domain.User{ID: "u1", Login: "a", PasswordHash: "h", DisplayName: "A", CreatedAt: now}, false); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateSession(ctx, domain.Session{
		ID: "s-exp", UserID: "u1", HouseholdID: "h1", TokenHash: "t-exp", CSRFToken: "c1",
		CreatedAt: now.Add(-2 * time.Hour), LastSeen: now.Add(-2 * time.Hour), ExpiresAt: now.Add(-time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateSession(ctx, domain.Session{
		ID: "s-live", UserID: "u1", HouseholdID: "h1", TokenHash: "t-live", CSRFToken: "c2",
		CreatedAt: now, LastSeen: now, ExpiresAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	usedAt := now.Add(-time.Hour).Unix()
	if _, err := db.Exec(db.Rebind(`INSERT INTO invite (id, household_id, token_hash, role, created_by, expires_at, used_at) VALUES
		('i-exp', 'h1', 'th1', 'member', 'u1', ?, NULL),
		('i-used', 'h1', 'th2', 'member', 'u1', ?, ?),
		('i-live', 'h1', 'th3', 'member', 'u1', ?, NULL)`),
		now.Add(-time.Minute).Unix(), now.Add(time.Hour).Unix(), usedAt, now.Add(time.Hour).Unix(),
	); err != nil {
		t.Fatal(err)
	}

	if err := st.PurgeExpired(ctx, now); err != nil {
		t.Fatal(err)
	}

	var sCount, iCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM session`).Scan(&sCount); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM invite`).Scan(&iCount); err != nil {
		t.Fatal(err)
	}
	if sCount != 1 || iCount != 1 {
		t.Fatalf("expected 1 live session and 1 live invite, got sessions=%d invites=%d", sCount, iCount)
	}
}
