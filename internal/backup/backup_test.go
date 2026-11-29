package backup_test

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	"mealplan/internal/backup"
	"mealplan/internal/store"
	"mealplan/internal/vault"
)

// testKey wyprowadza klucz kopii zapasowych z KEK-a testowego (przez prawdziwy vault).
func testKey(t *testing.T, seed byte) []byte {
	t.Helper()
	raw := make([]byte, 32)
	for i := range raw {
		raw[i] = seed + byte(i)
	}
	v, err := vault.Load(vault.Options{MasterKey: base64.StdEncoding.EncodeToString(raw)})
	if err != nil {
		t.Fatal(err)
	}
	k, err := v.BackupKey()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// prepareBackupSource otwiera prawdziwą bazę SQLite w t.TempDir z danymi i plikami.
func prepareBackupSource(t *testing.T) (dir, filesDir string) {
	t.Helper()
	dir = t.TempDir()
	dsn := "file:" + filepath.Join(dir, "mealplan.db") + "?_pragma=foreign_keys(1)"
	db, err := store.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO household (id, name, created_at) VALUES ('h1', 'Dom', 1)`); err != nil {
		t.Fatal(err)
	}
	filesDir = filepath.Join(dir, "files")
	if err := os.MkdirAll(filepath.Join(filesDir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filesDir, "dowod.pdf"), []byte("PDF-TREŚĆ-TESTOWA"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filesDir, "sub", "umowa.txt"), []byte("treść umowy"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, filesDir
}

func TestBackupRestoreRoundTrip(t *testing.T) {
	dir, filesDir := prepareBackupSource(t)
	out := filepath.Join(t.TempDir(), "kopia.homiebak")
	key := testKey(t, 1)

	db, err := store.Open("sqlite", "file:"+filepath.Join(dir, "mealplan.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	n, err := backup.Create(context.Background(), backup.Source{DB: db.DB, DBFile: filepath.Join(dir, "mealplan.db"), FilesDir: filesDir, Out: out, Key: key})
	if err != nil {
		t.Fatal(err)
	}
	if n <= 0 {
		t.Fatalf("archive suspiciously small: %d", n)
	}

	// Restore nigdy nie powinien dotknąć oryginalnego katalogu danych.
	outDir := filepath.Join(t.TempDir(), "odtworzone")
	if _, err := backup.Restore(out, outDir, key); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join(outDir, "mealplan.db"), filepath.Join(outDir, "files", "dowod.pdf"), filepath.Join(outDir, "files", "sub", "umowa.txt")} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("restored file missing: %s: %v", p, err)
		}
	}
	got, err := os.ReadFile(filepath.Join(outDir, "files", "dowod.pdf"))
	if err != nil || string(got) != "PDF-TREŚĆ-TESTOWA" {
		t.Fatalf("restored content: %q %v", got, err)
	}
	// Odtworzona baza otwiera się i zawiera dane gospodarstwa.
	rdb, err := store.Open("sqlite", "file:"+filepath.Join(outDir, "mealplan.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer rdb.Close()
	var name string
	if err := rdb.QueryRow(`SELECT name FROM household WHERE id = 'h1'`).Scan(&name); err != nil || name != "Dom" {
		t.Fatalf("restored household: %q %v", name, err)
	}
}

func TestBackupWithoutFilesDir(t *testing.T) {
	dir := t.TempDir()
	dsn := "file:" + filepath.Join(dir, "mealplan.db") + "?_pragma=foreign_keys(1)"
	db, err := store.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "kopia.homiebak")
	key := testKey(t, 1)
	if _, err := backup.Create(context.Background(), backup.Source{DB: db.DB, DBFile: filepath.Join(dir, "mealplan.db"), FilesDir: filepath.Join(dir, "files"), Out: out, Key: key}); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(t.TempDir(), "odtworzone")
	if _, err := backup.Restore(out, outDir, key); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(outDir, "mealplan.db")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(outDir, "files")); !os.IsNotExist(err) {
		t.Fatalf("empty files set must not create the directory: %v", err)
	}
}

func TestBackupTamperedByteFails(t *testing.T) {
	dir, filesDir := prepareBackupSource(t)
	out := filepath.Join(dir, "kopia.homiebak")
	key := testKey(t, 1)
	db, err := store.Open("sqlite", "file:"+filepath.Join(dir, "mealplan.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := backup.Create(context.Background(), backup.Source{DB: db.DB, DBFile: filepath.Join(dir, "mealplan.db"), FilesDir: filesDir, Out: out, Key: key}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}

	tamper := func(at int) []byte {
		cp := append([]byte(nil), raw...)
		cp[at] ^= 0xFF
		return cp
	}
	for _, at := range []int{0, 10, 40, len(raw) - 1, len(raw) / 2} {
		p := filepath.Join(t.TempDir(), "zepsuta.homiebak")
		if err := os.WriteFile(p, tamper(at), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := backup.Restore(p, filepath.Join(t.TempDir(), "out"), key); err == nil {
			t.Fatalf("restore must fail for a byte flipped at offset %d", at)
		}
	}
}

func TestBackupWrongKeyFails(t *testing.T) {
	dir, filesDir := prepareBackupSource(t)
	out := filepath.Join(dir, "kopia.homiebak")
	db, err := store.Open("sqlite", "file:"+filepath.Join(dir, "mealplan.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := backup.Create(context.Background(), backup.Source{DB: db.DB, DBFile: filepath.Join(dir, "mealplan.db"), FilesDir: filesDir, Out: out, Key: testKey(t, 1)}); err != nil {
		t.Fatal(err)
	}
	if _, err := backup.Restore(out, filepath.Join(t.TempDir(), "out"), testKey(t, 2)); err == nil {
		t.Fatal("restore must fail with a key derived from a different KEK")
	}
}

func TestRestoreRejectsWrongFormat(t *testing.T) {
	// Nie-archiwum i przyszła wersja formatu mają być odrzucone czytelnym błędem.
	junk := filepath.Join(t.TempDir(), "junk.homiebak")
	if err := os.WriteFile(junk, []byte("to nie jest kopia zapasowa"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := backup.Restore(junk, filepath.Join(t.TempDir(), "out"), testKey(t, 1)); err == nil {
		t.Fatal("expected format error")
	}
}
