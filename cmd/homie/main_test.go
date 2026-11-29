package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mealplan/internal/auth"
	"mealplan/internal/domain"
	"mealplan/internal/store"
)

func TestOperatorCLI(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	filesDir := filepath.Join(dir, "files")
	if err := os.MkdirAll(filepath.Join(filesDir, "documents"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filesDir, "documents", "doc1.bin"), []byte("1234567890"), 0o600); err != nil {
		t.Fatal(err)
	}

	dsn := "file:" + dbPath + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
	getenv := func(k string) string {
		switch k {
		case "HOMIE_DB_DRIVER":
			return "sqlite"
		case "HOMIE_DB_DSN":
			return dsn
		case "HOMIE_FILES_DIR":
			return filesDir
		default:
			return ""
		}
	}

	db, err := store.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := db.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	st := store.New(db)
	svc, err := auth.NewService(st, auth.Config{
		SessionIdle: time.Hour,
		SessionMax:  24 * time.Hour,
		InviteTTL:   72 * time.Hour,
		Hasher:      auth.Hasher{Time: 1, Memory: 8 * 1024, Threads: 1},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	g, err := svc.Setup(ctx, auth.SetupInput{
		HouseholdName: "Dom",
		Login:         "alice@example.com",
		Password:      "initial-strong-pass",
		DisplayName:   "Alicja",
	})
	if err != nil {
		t.Fatal(err)
	}
	p, err := svc.Authenticate(ctx, g.Token)
	if err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	// 1. Reset password via CLI
	var errBuf bytes.Buffer
	if err := runUsersResetPassword(getenv, &errBuf, "alice@example.com"); err != nil {
		t.Fatalf("runUsersResetPassword: %v", err)
	}
	outStr := errBuf.String()
	const prefix = "Temporary password for alice@example.com: "
	if !strings.HasPrefix(outStr, prefix) {
		t.Fatalf("unexpected stderr output: %q", outStr)
	}
	tempPW := strings.TrimSpace(strings.TrimPrefix(outStr, prefix))
	if len(tempPW) != 16 {
		t.Fatalf("expected 16-char password, got %d (%q)", len(tempPW), tempPW)
	}

	// Verify old session is gone and new password works
	db2, err := store.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	svc2, err := auth.NewService(store.New(db2), auth.Config{
		SessionIdle: time.Hour,
		SessionMax:  24 * time.Hour,
		InviteTTL:   72 * time.Hour,
		Hasher:      auth.DefaultHasher,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc2.Authenticate(ctx, g.Token); err == nil {
		t.Fatal("expected old session invalidated")
	}
	if _, err := svc2.Login(ctx, "alice@example.com", tempPW, "127.0.0.1"); err != nil {
		t.Fatalf("login with temp password failed: %v", err)
	}
	_ = db2.Close()

	// 2. Disable and enable household
	var hhBuf bytes.Buffer
	if err := runHouseholdsToggle(getenv, &hhBuf, p.HouseholdID, true); err != nil {
		t.Fatalf("disable household: %v", err)
	}
	var opsBuf bytes.Buffer
	if err := runOps(getenv, &opsBuf); err != nil {
		t.Fatalf("runOps: %v", err)
	}
	opsOut := opsBuf.String()
	for _, want := range []string{
		"households_active: 0",
		"households_disabled: 1",
		"users: 1",
		"pending_registrations: 0",
		"files_bytes: 10",
		"push_subscriptions: 0",
	} {
		if !strings.Contains(opsOut, want) {
			t.Errorf("ops output missing %q:\n%s", want, opsOut)
		}
	}

	if err := runHouseholdsToggle(getenv, &hhBuf, p.HouseholdID, false); err != nil {
		t.Fatalf("enable household: %v", err)
	}
	var opsBuf2 bytes.Buffer
	if err := runOps(getenv, &opsBuf2); err != nil {
		t.Fatalf("runOps 2: %v", err)
	}
	if !strings.Contains(opsBuf2.String(), "households_active: 1") {
		t.Fatalf("expected active household after enable:\n%s", opsBuf2.String())
	}
	_ = domain.AuditHouseholdDisabled
}
