package config

import (
	"path/filepath"
	"testing"
	"time"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadDefaults(t *testing.T) {
	c, err := Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.Mode != ModeSelfhost || c.Addr != ":8080" || c.DBDriver != "sqlite" || !c.CookieSecure {
		t.Fatalf("unexpected defaults: %+v", c)
	}
	if c.SessionIdle != 7*24*time.Hour || c.SessionMax != 30*24*time.Hour {
		t.Fatalf("unexpected session defaults: %+v", c)
	}
}

func TestLoadOverrides(t *testing.T) {
	c, err := Load(env(map[string]string{
		"HOMIE_MODE":          "hosted",
		"HOMIE_ADDR":          "127.0.0.1:9000",
		"HOMIE_DB_DRIVER":     "postgres",
		"HOMIE_DB_DSN":        "postgres://x",
		"HOMIE_COOKIE_SECURE": "false",
		"HOMIE_SESSION_IDLE":  "1h",
		"HOMIE_SESSION_MAX":   "24h",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Mode != ModeHosted || c.Addr != "127.0.0.1:9000" || c.DBDriver != "postgres" ||
		c.DBDSN != "postgres://x" || c.CookieSecure || c.SessionIdle != time.Hour || c.SessionMax != 24*time.Hour {
		t.Fatalf("unexpected config: %+v", c)
	}
}

func TestLoadRejectsInvalid(t *testing.T) {
	cases := map[string]map[string]string{
		"mode":           {"HOMIE_MODE": "cloud"},
		"driver":         {"HOMIE_DB_DRIVER": "mysql"},
		"bool":           {"HOMIE_COOKIE_SECURE": "maybe"},
		"duration":       {"HOMIE_SESSION_IDLE": "soon"},
		"max below idle": {"HOMIE_SESSION_IDLE": "48h", "HOMIE_SESSION_MAX": "24h"},
		"bad proxy":      {"HOMIE_TRUSTED_PROXIES": "10.0.0.1,not-an-ip"},
		"bad cidr":       {"HOMIE_TRUSTED_PROXIES": "10.0.0.1/99"},
	}
	for name, m := range cases {
		if _, err := Load(env(m)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestLoadTrustedProxiesAndSecretKey(t *testing.T) {
	c, err := Load(env(map[string]string{
		"HOMIE_TRUSTED_PROXIES": "10.0.0.0/8, 127.0.0.1",
		"HOMIE_SECRET_KEY":      "super-secret-passphrase",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.TrustedProxies) != 2 {
		t.Fatalf("expected 2 trusted proxies, got %d", len(c.TrustedProxies))
	}
	if len(c.SecretKey) != 32 {
		t.Fatalf("expected 32-byte derived secret key, got %d", len(c.SecretKey))
	}
}

// FilesDir: zmienna wygrywa; domyślnie files/ obok pliku bazy SQLite, dla Postgresa
// i baz w pamięci katalog roboczy (./files).
func TestLoadFilesDir(t *testing.T) {
	c, err := Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.FilesDir != filepath.Join(".", "files") {
		t.Fatalf("default in-memory DSN files dir: %q", c.FilesDir)
	}
	c, err = Load(env(map[string]string{"HOMIE_DB_DSN": "file:/data/homie/mealplan.db?_pragma=foreign_keys(1)"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.FilesDir != "/data/homie/files" {
		t.Fatalf("default sqlite files dir: %q", c.FilesDir)
	}
	c, err = Load(env(map[string]string{"HOMIE_DB_DRIVER": "postgres", "HOMIE_DB_DSN": "postgres://x"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.FilesDir != "./files" {
		t.Fatalf("postgres files dir: %q", c.FilesDir)
	}
	c, err = Load(env(map[string]string{"HOMIE_FILES_DIR": "/mnt/sejf"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.FilesDir != "/mnt/sejf" {
		t.Fatalf("env override: %q", c.FilesDir)
	}
}

func TestLoadFilesQuotaBytes(t *testing.T) {
	c, err := Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.FilesQuotaBytes != 0 {
		t.Fatalf("default quota: %d, want 0", c.FilesQuotaBytes)
	}
	c, err = Load(env(map[string]string{"HOMIE_FILES_QUOTA_BYTES": "1073741824"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.FilesQuotaBytes != 1073741824 {
		t.Fatalf("parsed quota: %d", c.FilesQuotaBytes)
	}
	for _, bad := range []string{"-1", "abc", "10mb"} {
		if _, err := Load(env(map[string]string{"HOMIE_FILES_QUOTA_BYTES": bad})); err == nil {
			t.Fatalf("expected error for HOMIE_FILES_QUOTA_BYTES=%q", bad)
		}
	}
}
