package vault_test

import (
	"bytes"
	"encoding/base64"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mealplan/internal/vault"
)

// testKEK buduje poprawny KEK (32 bajty) w base64 do zmiennych i plików.
func testKEK(seed byte) string {
	key := make([]byte, 32)
	for i := range key {
		key[i] = seed + byte(i)
	}
	return base64.StdEncoding.EncodeToString(key)
}

func TestSealOpenRoundTrip(t *testing.T) {
	dek := mustGenerateDEK(t)
	plain := []byte("sk-or-v1-TEST-KEY-1234567890")
	sealed, err := vault.Seal(dek, plain)
	if err != nil {
		t.Fatal(err)
	}
	got, err := vault.Open(dek, sealed)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("round trip: %q", got)
	}
}

func TestOpenWithWrongKeyFails(t *testing.T) {
	dek := mustGenerateDEK(t)
	other := mustGenerateDEK(t)
	sealed, err := vault.Seal(dek, []byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := vault.Open(other, sealed); err == nil {
		t.Fatal("expected error with a different key")
	}
	if _, err := vault.Open(dek, sealed[:len(sealed)-1]); err == nil {
		t.Fatal("expected error for truncated data")
	}
}

func TestWrapUnwrapDEKRoundTrip(t *testing.T) {
	v, err := vault.Load(vault.Options{MasterKey: testKEK(1)})
	if err != nil {
		t.Fatal(err)
	}
	dek := mustGenerateDEK(t)
	wrapped, err := v.WrapDEK(dek)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(wrapped, dek) {
		t.Fatal("wrapped DEK must not contain the raw DEK")
	}
	got, err := v.UnwrapDEK(wrapped)
	if err != nil || !bytes.Equal(got, dek) {
		t.Fatalf("unwrap: %v %x", err, got)
	}
	// Ten sam DEK zawinięty drugi raz daje inny szyfrogram (losowy nonce).
	wrapped2, err := v.WrapDEK(dek)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(wrapped, wrapped2) {
		t.Fatal("two wraps of the same DEK must differ (unique nonces)")
	}
}

func TestUnwrapWithOtherKEKFails(t *testing.T) {
	v1, err := vault.Load(vault.Options{MasterKey: testKEK(1)})
	if err != nil {
		t.Fatal(err)
	}
	v2, err := vault.Load(vault.Options{MasterKey: testKEK(2)})
	if err != nil {
		t.Fatal(err)
	}
	dek := mustGenerateDEK(t)
	wrapped, err := v1.WrapDEK(dek)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v2.UnwrapDEK(wrapped); err == nil {
		t.Fatal("expected error unwrapping with a different KEK")
	}
}

// Rotacja KEK-a: dane zawinięte starym sejfem muszą dać się odwinąć i zawinąć nowym
// bez utraty danych; po rotacji stary KEK przestaje odszyfrowywać.
func TestKEKRotationKeepsData(t *testing.T) {
	old, err := vault.Load(vault.Options{MasterKey: testKEK(1)})
	if err != nil {
		t.Fatal(err)
	}
	new, err := vault.Load(vault.Options{MasterKey: testKEK(2)})
	if err != nil {
		t.Fatal(err)
	}
	dek := mustGenerateDEK(t)
	data, err := vault.Seal(dek, []byte("document contents"))
	if err != nil {
		t.Fatal(err)
	}
	wrapped, err := old.WrapDEK(dek)
	if err != nil {
		t.Fatal(err)
	}

	raw, err := old.UnwrapDEK(wrapped)
	if err != nil {
		t.Fatal(err)
	}
	rewrapped, err := new.WrapDEK(raw)
	if err != nil {
		t.Fatal(err)
	}
	got, err := new.UnwrapDEK(rewrapped)
	if err != nil || !bytes.Equal(got, dek) {
		t.Fatalf("after rotation: %v %x", err, got)
	}
	plain, err := vault.Open(dek, data)
	if err != nil || string(plain) != "document contents" {
		t.Fatalf("encrypted data changed during rotation: %v %q", err, plain)
	}
	if _, err := old.UnwrapDEK(rewrapped); err == nil {
		t.Fatal("old KEK must no longer unwrap rotated DEKs")
	}
}

func TestBackupKeyDiffersFromKEK(t *testing.T) {
	v, err := vault.Load(vault.Options{MasterKey: testKEK(1)})
	if err != nil {
		t.Fatal(err)
	}
	b1, err := v.BackupKey()
	if err != nil {
		t.Fatal(err)
	}
	b2, err := v.BackupKey()
	if err != nil {
		t.Fatal(err)
	}
	if len(b1) != 32 || !bytes.Equal(b1, b2) {
		t.Fatalf("backup key must be deterministic and 32 bytes, got %x and %x", b1, b2)
	}
	if bytes.Equal(b1, v.KEKForTest()) {
		t.Fatal("backup key must differ from the KEK (domain separation)")
	}
	other, err := vault.Load(vault.Options{MasterKey: testKEK(2)})
	if err != nil {
		t.Fatal(err)
	}
	b3, err := other.BackupKey()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(b1, b3) {
		t.Fatal("different KEKs must derive different backup keys")
	}
}

func TestLoadMasterKeyFromEnv(t *testing.T) {
	if _, err := vault.Load(vault.Options{MasterKey: "not base64!!"}); err == nil {
		t.Fatal("expected error for invalid base64")
	}
	short := base64.StdEncoding.EncodeToString(make([]byte, 16))
	if _, err := vault.Load(vault.Options{MasterKey: short}); err == nil {
		t.Fatal("expected error for a key shorter than 32 bytes")
	}
	long := base64.StdEncoding.EncodeToString(make([]byte, 64))
	if _, err := vault.Load(vault.Options{MasterKey: long}); err == nil {
		t.Fatal("expected error for a key longer than 32 bytes")
	}
	if _, err := vault.Load(vault.Options{MasterKey: testKEK(1), MasterKeyFile: "/tmp/x"}); err == nil {
		t.Fatal("expected error when both key sources are set")
	}
}

func TestLoadMasterKeyFromFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "master.key")
	if err := os.WriteFile(path, []byte(testKEK(3)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	v, err := vault.Load(vault.Options{MasterKeyFile: path})
	if err != nil {
		t.Fatal(err)
	}
	b, err := v.BackupKey()
	if err != nil {
		t.Fatal(err)
	}
	other, err := vault.Load(vault.Options{MasterKey: testKEK(3)})
	if err != nil {
		t.Fatal(err)
	}
	ob, err := other.BackupKey()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b, ob) {
		t.Fatal("file and env with the same key must yield the same KEK")
	}
	if _, err := vault.Load(vault.Options{MasterKeyFile: filepath.Join(dir, "missing.key")}); err == nil {
		t.Fatal("expected error for a missing key file")
	}
}

// Brak zmiennej i pliku: homie.key musi powstać z uprawnieniami 0600, a kolejny start
// ma użyć dokładnie tego samego klucza.
func TestLoadGeneratesKeyFileNextToDatabase(t *testing.T) {
	dir := t.TempDir()
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	v, err := vault.Load(vault.Options{KeyDir: dir, AllowGenerate: true, Log: log})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, vault.KeyFileName)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("generated key file: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("generated key file perms = %o, want 600", uint32(perm))
	}
	b1, err := v.BackupKey()
	if err != nil {
		t.Fatal(err)
	}
	v2, err := vault.Load(vault.Options{KeyDir: dir, AllowGenerate: true})
	if err != nil {
		t.Fatal(err)
	}
	b2, err := v2.BackupKey()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatal("second start must load the same generated key")
	}
}

// Katalog niezapisywalny: jasny błąd startu z instrukcją ustawienia HOMIE_MASTER_KEY.
func TestLoadGeneratedKeyUnwritableDirFails(t *testing.T) {
	file := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := vault.Load(vault.Options{KeyDir: file, AllowGenerate: true})
	if err == nil || !strings.Contains(err.Error(), "HOMIE_MASTER_KEY") {
		t.Fatalf("expected error mentioning HOMIE_MASTER_KEY, got %v", err)
	}
}

func mustGenerateDEK(t *testing.T) []byte {
	t.Helper()
	dek, err := vault.GenerateDEK()
	if err != nil || len(dek) != 32 {
		t.Fatalf("generate DEK: %v %d", err, len(dek))
	}
	// Dwa wywołania nigdy nie zwracają tego samego klucza.
	other, err := vault.GenerateDEK()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(dek, other) {
		t.Fatal("DEKs must be random")
	}
	return dek
}
