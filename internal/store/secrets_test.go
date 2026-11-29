package store_test

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"io"
	"strings"
	"testing"
	"time"

	"mealplan/internal/domain"
	"mealplan/internal/store"
	"mealplan/internal/store/storetest"
)

// encV1Blob buduje blob w starym formacie enc:v1: (globalny klucz, AES-256-GCM),
// żeby testy mogły symulować dane zapisane przed migracją na DEK.
func encV1Blob(t *testing.T, key []byte, plain string) string {
	t.Helper()
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		t.Fatal(err)
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return "enc:v1:" + base64.StdEncoding.EncodeToString(sealed)
}

// legacyKey zwraca 32-bajtowy klucz "HOMIE_SECRET_KEY" z ustalonym seedem.
func legacyKey(seed byte) []byte {
	k := make([]byte, 32)
	for i := range k {
		k[i] = seed + byte(i)
	}
	return k
}

func TestSecretRoundTripUsesHouseholdDEK(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	seedTwoHouseholds(t, s)

	if err := s.SetAssistantSettings(ctx, "hA", "sk-or-v1-TEST", "vendor/model"); err != nil {
		t.Fatal(err)
	}
	var rawDB string
	if err := s.DB().QueryRow(`SELECT openrouter_key FROM household WHERE id = 'hA'`).Scan(&rawDB); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(rawDB, "enc:v2:") || strings.Contains(rawDB, "sk-or-v1-TEST") {
		t.Fatalf("expected enc:v2 blob, got %q", rawDB)
	}
	// DEK w bazie leży wyłącznie zawinięty; wiersz powstał leniwie przy pierwszym użyciu.
	var wrapped string
	if err := s.DB().QueryRow(`SELECT wrapped_dek FROM household_key WHERE household_id = 'hA'`).Scan(&wrapped); err != nil {
		t.Fatalf("household_key row: %v", err)
	}
	if strings.TrimSpace(wrapped) == "" || base64ValueLooksPlaintext(wrapped, "sk-or-v1-TEST") {
		t.Fatal("wrapped DEK must not contain the secret material")
	}
	if k, m, err := s.AssistantSettings(ctx, "hA"); err != nil || k != "sk-or-v1-TEST" || m != "vendor/model" {
		t.Fatalf("round trip: %q %q %v", k, m, err)
	}
}

// base64ValueLooksPlaintext to pomocnicza asercja: zdekodowany blob nie może zawierać sekretu.
func base64ValueLooksPlaintext(encoded, secret string) bool {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return false
	}
	return strings.Contains(string(raw), secret)
}

// Ten sam sekret w dwóch gospodarstwach daje różne zapisy (osobne DEK-i i nonce-y).
func TestSecretsArePerHousehold(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	seedTwoHouseholds(t, s)

	if err := s.SetAssistantSettings(ctx, "hA", "sk-or-SHARED", "vendor/model"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAssistantSettings(ctx, "hB", "sk-or-SHARED", "vendor/model"); err != nil {
		t.Fatal(err)
	}
	var rawA, rawB string
	if err := s.DB().QueryRow(`SELECT openrouter_key FROM household WHERE id = 'hA'`).Scan(&rawA); err != nil {
		t.Fatal(err)
	}
	if err := s.DB().QueryRow(`SELECT openrouter_key FROM household WHERE id = 'hB'`).Scan(&rawB); err != nil {
		t.Fatal(err)
	}
	if rawA == rawB {
		t.Fatal("two households must not share ciphertext")
	}
	if kA, _, _ := s.AssistantSettings(ctx, "hA"); kA != "sk-or-SHARED" {
		t.Fatalf("hA: %q", kA)
	}
	if kB, _, _ := s.AssistantSettings(ctx, "hB"); kB != "sk-or-SHARED" {
		t.Fatalf("hB: %q", kB)
	}
}

func TestWriteWithoutVaultIsRejected(t *testing.T) {
	ctx := context.Background()
	db := storetest.Open(t)
	s := store.New(db) // celowo bez sejfu
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	if err := s.CreateHouseholdWithAdmin(ctx, domain.Household{ID: "h1", Name: "Dom", CreatedAt: now},
		domain.User{ID: "u1", Login: "a", PasswordHash: "h", DisplayName: "A", CreatedAt: now}, false); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAssistantSettings(ctx, "h1", "sk-or-X", "m"); err == nil {
		t.Fatal("saving a secret without a vault must fail (secure by default)")
	}
	// Usunięcie sekretu (pusta wartość) zawsze działa.
	if err := s.SetAssistantSettings(ctx, "h1", "", "m"); err != nil {
		t.Fatalf("empty secret: %v", err)
	}
}

func TestLegacyPlaintextUpgradedOnRead(t *testing.T) {
	s := newStore(t)
	seedTwoHouseholds(t, s)
	if _, err := s.DB().Exec(`UPDATE household SET openrouter_key = 'sk-or-PLAIN' WHERE id = 'hA'`); err != nil {
		t.Fatal(err)
	}
	if k, err := firstAssistantKey(t, s, "hA"); err != nil || k != "sk-or-PLAIN" {
		t.Fatalf("plaintext read: %q %v", k, err)
	}
	var rawDB string
	if err := s.DB().QueryRow(`SELECT openrouter_key FROM household WHERE id = 'hA'`).Scan(&rawDB); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(rawDB, "enc:v2:") {
		t.Fatalf("plaintext must be upgraded on read, got %q", rawDB)
	}
}

// enc:v1: jest czytany przy pomocy HOMIE_SECRET_KEY i podnoszony do enc:v2:; po
// podniesieniu legacy klucz przestaje być potrzebny.
func TestLegacyV1UpgradedOnRead(t *testing.T) {
	ctx := context.Background()
	legacy := legacyKey(9)
	s := newStore(t)
	seedTwoHouseholds(t, s)
	blob := encV1Blob(t, legacy, "sk-or-OLD")
	if _, err := s.DB().Exec(s.DB().Rebind(`UPDATE household SET openrouter_key = ? WHERE id = 'hA'`), blob); err != nil {
		t.Fatal(err)
	}
	stLegacy := store.New(s.DB()).WithVault(testVault(t, 1)).WithSecretKey(legacy)
	if k, err := firstAssistantKey(t, stLegacy, "hA"); err != nil || k != "sk-or-OLD" {
		t.Fatalf("v1 read: %q %v", k, err)
	}
	var rawDB string
	if err := s.DB().QueryRow(`SELECT openrouter_key FROM household WHERE id = 'hA'`).Scan(&rawDB); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(rawDB, "enc:v2:") {
		t.Fatalf("v1 must be upgraded on read, got %q", rawDB)
	}
	// Po podniesieniu: odczyt bez legacy klucza nadal działa.
	if k, err := firstAssistantKey(t, s, "hA"); err != nil || k != "sk-or-OLD" {
		t.Fatalf("read after upgrade without legacy key: %q %v", k, err)
	}
	// enc:v1: bez legacy klucza to błąd (nie może być milcząco potraktowany jako jawny tekst).
	if _, err := s.DB().Exec(s.DB().Rebind(`UPDATE household SET openrouter_key = ? WHERE id = 'hB'`), encV1Blob(t, legacy, "sk-or-OTHER")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.AssistantSettings(ctx, "hB"); err == nil {
		t.Fatal("reading enc:v1 without the legacy key must fail")
	}
}

func firstAssistantKey(t *testing.T, s *store.Store, householdID string) (string, error) {
	t.Helper()
	k, _, err := s.AssistantSettings(context.Background(), householdID)
	return k, err
}

// Rotacja KEK-a: po rewrapie czyta nowy sejf, stary przestaje odszyfrowywać.
func TestRotateHouseholdKeys(t *testing.T) {
	ctx := context.Background()
	oldVault, newVault := testVault(t, 1), testVault(t, 2)
	db := storetest.Open(t)
	s := store.New(db).WithVault(oldVault)
	seedTwoHouseholds(t, s)

	if err := s.SetAssistantSettings(ctx, "hA", "sk-or-ROTATE", "m"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAssistantSettings(ctx, "hB", "sk-or-ROTATE2", ""); err != nil {
		t.Fatal(err)
	}

	// Puste sejfy też przechodzą (brak DEK-ów = nic do roboty).
	emptyDB := storetest.Open(t)
	if n, err := store.New(emptyDB).WithVault(oldVault).RotateHouseholdKeys(ctx, oldVault, newVault); err != nil || n != 0 {
		t.Fatalf("rotate with no DEKs: %d %v", n, err)
	}

	n, err := s.RotateHouseholdKeys(ctx, oldVault, newVault)
	if err != nil || n != 2 {
		t.Fatalf("rotate: %d %v", n, err)
	}

	// Nowy sejf czyta wszystkie sekrety; stary już nie.
	sNew := store.New(db).WithVault(newVault)
	if k, _, err := sNew.AssistantSettings(ctx, "hA"); err != nil || k != "sk-or-ROTATE" {
		t.Fatalf("after rotation hA: %q %v", k, err)
	}
	if k, _, err := sNew.AssistantSettings(ctx, "hB"); err != nil || k != "sk-or-ROTATE2" {
		t.Fatalf("after rotation hB: %q %v", k, err)
	}
	if _, _, err := s.AssistantSettings(ctx, "hA"); err == nil {
		t.Fatal("old KEK must stop working after rotation")
	}
}
