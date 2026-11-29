// Package config loads runtime configuration from HOMIE_* environment variables.
// (Homie dawniej nazywał się Mealplan; zmienne miały wtedy prefix MEALPLAN_.)
package config

import (
	"crypto/sha256"
	"fmt"
	"net/netip"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Mode string

const (
	ModeSelfhost Mode = "selfhost"
	ModeHosted   Mode = "hosted"
)

type RegistrationMode string

const (
	RegistrationClosed RegistrationMode = "closed"
	RegistrationOpen   RegistrationMode = "open"
)

type SMTPConfig struct {
	Host string
	Port int
	User string
	Pass string
	From string
}

// Configured reports whether SMTP has the minimum required fields (host and from).
func (s SMTPConfig) Configured() bool {
	return strings.TrimSpace(s.Host) != "" && strings.TrimSpace(s.From) != ""
}

type Config struct {
	Mode         Mode
	Registration RegistrationMode
	Addr         string
	DBDriver     string // "sqlite" or "postgres"
	DBDSN        string
	CookieSecure bool
	SessionIdle  time.Duration
	SessionMax   time.Duration
	// FilesDir to katalog plików aplikacji (dziś: zaszyfrowane dokumenty). Wchodzi do
	// kopii zapasowej (`homie backup` pakuje cały katalog), więc dokumenty lądują tam
	// samowolnie. Domyślnie files/ obok pliku bazy SQLite, dla Postgresa ./files.
	FilesDir        string
	FilesQuotaBytes int64 // HOMIE_FILES_QUOTA_BYTES: 0 = bez limitu
	TrustedProxies  []netip.Prefix
	SecretKey       []byte
	MasterKey       string // HOMIE_MASTER_KEY: base64 klucza KEK (dokładnie 32 B po dekodowaniu)
	MasterKeyFile   string // HOMIE_MASTER_KEY_FILE: plik z base64 klucza KEK
	SMTP            SMTPConfig
}

// Nazwa pliku bazy zachowuje starą nazwę projektu: zmiana na homie.db utworzyłaby
// istniejącym instalacjom nową, pustą bazę. Dane Mealplana zostają bezstratnie.
const defaultSQLiteDSN = "file:mealplan.db?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"

func Load(getenv func(string) string) (Config, error) {
	c := Config{
		Mode:         ModeSelfhost,
		Registration: RegistrationClosed,
		Addr:         ":8080",
		DBDriver:     "sqlite",
		DBDSN:        defaultSQLiteDSN,
		CookieSecure: true,
		SessionIdle:  7 * 24 * time.Hour,
		SessionMax:   30 * 24 * time.Hour,
		SMTP:         SMTPConfig{Port: 587},
	}
	if v := getenv("HOMIE_MODE"); v != "" {
		c.Mode = Mode(v)
	}
	if c.Mode != ModeSelfhost && c.Mode != ModeHosted {
		return Config{}, fmt.Errorf("HOMIE_MODE: unknown mode %q", c.Mode)
	}
	if v := getenv("HOMIE_REGISTRATION"); v != "" {
		c.Registration = RegistrationMode(v)
	}
	if c.Registration != RegistrationClosed && c.Registration != RegistrationOpen {
		return Config{}, fmt.Errorf("HOMIE_REGISTRATION: unknown mode %q", c.Registration)
	}
	if v := getenv("HOMIE_ADDR"); v != "" {
		c.Addr = v
	}
	if v := getenv("HOMIE_DB_DRIVER"); v != "" {
		c.DBDriver = v
	}
	if c.DBDriver != "sqlite" && c.DBDriver != "postgres" {
		return Config{}, fmt.Errorf("HOMIE_DB_DRIVER: unknown driver %q", c.DBDriver)
	}
	if v := getenv("HOMIE_DB_DSN"); v != "" {
		c.DBDSN = v
	}
	// Katalog plików (dokumenty): zmienna wygrywa; domyślnie files/ obok pliku bazy
	// SQLite (jak klucz awaryjny i kopie zapasowe), dla Postgresa katalog roboczy.
	if v := getenv("HOMIE_FILES_DIR"); v != "" {
		c.FilesDir = v
	} else if c.DBDriver == "sqlite" {
		if f := SQLiteFileFromDSN(c.DBDSN); f != "" {
			c.FilesDir = filepath.Join(filepath.Dir(f), "files")
		}
	}
	if c.FilesDir == "" {
		c.FilesDir = "./files"
	}
	if v := strings.TrimSpace(getenv("HOMIE_FILES_QUOTA_BYTES")); v != "" {
		q, err := strconv.ParseInt(v, 10, 64)
		if err != nil || q < 0 {
			return Config{}, fmt.Errorf("HOMIE_FILES_QUOTA_BYTES: invalid byte quota %q", v)
		}
		c.FilesQuotaBytes = q
	}
	if v := getenv("HOMIE_COOKIE_SECURE"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("HOMIE_COOKIE_SECURE: %w", err)
		}
		c.CookieSecure = b
	}
	if err := parseDuration(getenv, "HOMIE_SESSION_IDLE", &c.SessionIdle); err != nil {
		return Config{}, err
	}
	if err := parseDuration(getenv, "HOMIE_SESSION_MAX", &c.SessionMax); err != nil {
		return Config{}, err
	}
	if c.SessionMax < c.SessionIdle {
		return Config{}, fmt.Errorf("HOMIE_SESSION_MAX must not be shorter than HOMIE_SESSION_IDLE")
	}
	if v := getenv("HOMIE_TRUSTED_PROXIES"); v != "" {
		proxies, err := parseTrustedProxies(v)
		if err != nil {
			return Config{}, fmt.Errorf("HOMIE_TRUSTED_PROXIES: %w", err)
		}
		c.TrustedProxies = proxies
	}
	if v := getenv("HOMIE_SECRET_KEY"); v != "" {
		sum := sha256.Sum256([]byte(v))
		c.SecretKey = sum[:]
	}
	// KEK sejfu (szyfrowanie w spoczynku): wartość albo plik; walidację base64 i długości
	// robi vault.Load, żeby komunikat błędu wskazywał jedno miejsce. Oba ustawione naraz
	// to błąd — rozstrzyga go vault.
	c.MasterKey = getenv("HOMIE_MASTER_KEY")
	c.MasterKeyFile = getenv("HOMIE_MASTER_KEY_FILE")
	c.SMTP.Host = strings.TrimSpace(getenv("HOMIE_SMTP_HOST"))
	if v := strings.TrimSpace(getenv("HOMIE_SMTP_PORT")); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil || p < 1 || p > 65535 {
			return Config{}, fmt.Errorf("HOMIE_SMTP_PORT: invalid port %q", v)
		}
		c.SMTP.Port = p
	}
	c.SMTP.User = getenv("HOMIE_SMTP_USER")
	c.SMTP.Pass = getenv("HOMIE_SMTP_PASS")
	c.SMTP.From = strings.TrimSpace(getenv("HOMIE_SMTP_FROM"))
	return c, nil
}

// SQLiteFileFromDSN wyciąga ścieżkę pliku z DSN SQLite (do lokalizacji katalogu danych:
// klucza awaryjnego, plików dokumentów i kopii zapasowych). Zwraca "" dla bazy w pamięci.
func SQLiteFileFromDSN(dsn string) string {
	s := strings.TrimPrefix(dsn, "file:")
	if i := strings.IndexByte(s, '?'); i >= 0 {
		s = s[:i]
	}
	if s == "" || s == ":memory:" {
		return ""
	}
	return s
}

func parseTrustedProxies(raw string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, part := range strings.Split(raw, ",") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if strings.Contains(p, "/") {
			pfx, err := netip.ParsePrefix(p)
			if err != nil {
				return nil, fmt.Errorf("invalid CIDR %q: %w", p, err)
			}
			out = append(out, pfx.Masked())
		} else {
			ip, err := netip.ParseAddr(p)
			if err != nil {
				return nil, fmt.Errorf("invalid IP %q: %w", p, err)
			}
			out = append(out, netip.PrefixFrom(ip, ip.BitLen()))
		}
	}
	return out, nil
}

func parseDuration(getenv func(string) string, key string, dst *time.Duration) error {
	v := getenv(key)
	if v == "" {
		return nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return fmt.Errorf("%s: invalid duration %q", key, v)
	}
	*dst = d
	return nil
}
