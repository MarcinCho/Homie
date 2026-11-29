package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"mealplan/internal/assets"
	"mealplan/internal/assistant"
	"mealplan/internal/auth"
	"mealplan/internal/backup"
	"mealplan/internal/calendar"
	"mealplan/internal/config"
	"mealplan/internal/documents"
	"mealplan/internal/domain"
	"mealplan/internal/finance"
	"mealplan/internal/httpapi"
	"mealplan/internal/importer"
	"mealplan/internal/mail"
	"mealplan/internal/mealprep"
	"mealplan/internal/nutrition"
	"mealplan/internal/pantry"
	"mealplan/internal/plan"
	"mealplan/internal/product"
	"mealplan/internal/recipe"
	"mealplan/internal/reminders"
	"mealplan/internal/shopping"
	"mealplan/internal/spa"
	"mealplan/internal/store"
	"mealplan/internal/tasks"
	"mealplan/internal/vault"
	"mealplan/web"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "backup":
			if err := runBackup(log, os.Args[2:]); err != nil {
				log.Error("fatal", "err", err)
				os.Exit(1)
			}
			return
		case "restore":
			if err := runRestore(log, os.Args[2:]); err != nil {
				log.Error("fatal", "err", err)
				os.Exit(1)
			}
			return
		case "keys":
			if len(os.Args) < 3 || os.Args[2] != "rotate" {
				fmt.Fprintln(os.Stderr, "usage: homie keys rotate [--new-key base64 | --new-key-file path]")
				os.Exit(2)
			}
			if err := runKeysRotate(log, os.Args[3:]); err != nil {
				log.Error("fatal", "err", err)
				os.Exit(1)
			}
			return
		case "users":
			if len(os.Args) != 4 || os.Args[2] != "reset-password" {
				fmt.Fprintln(os.Stderr, "usage: homie users reset-password <login>")
				os.Exit(2)
			}
			if err := runUsersResetPassword(os.Getenv, os.Stderr, os.Args[3]); err != nil {
				log.Error("fatal", "err", err)
				os.Exit(1)
			}
			return
		case "households":
			if len(os.Args) != 4 || (os.Args[2] != "disable" && os.Args[2] != "enable") {
				fmt.Fprintln(os.Stderr, "usage: homie households <disable|enable> <id>")
				os.Exit(2)
			}
			if err := runHouseholdsToggle(os.Getenv, os.Stderr, os.Args[3], os.Args[2] == "disable"); err != nil {
				log.Error("fatal", "err", err)
				os.Exit(1)
			}
			return
		case "ops":
			if err := runOps(os.Getenv, os.Stdout); err != nil {
				log.Error("fatal", "err", err)
				os.Exit(1)
			}
			return
		case "healthcheck":
			if err := runHealthcheck(os.Getenv("HOMIE_ADDR")); err != nil {
				os.Exit(1)
			}
			return
		}
	}
	healthcheck := flag.Bool("healthcheck", false, "probe local /healthz endpoint and exit")
	flag.Parse()
	if *healthcheck {
		if err := runHealthcheck(os.Getenv("HOMIE_ADDR")); err != nil {
			os.Exit(1)
		}
		return
	}
	if err := run(log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func runHealthcheck(addr string) error {
	if addr == "" {
		addr = ":8080"
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		port = "8080"
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + port + "/healthz")
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	return nil
}

func run(log *slog.Logger) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	db, err := store.Open(cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		return err
	}
	defer db.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := db.Migrate(ctx); err != nil {
		return err
	}
	// Sejf (KEK) jest obowiązkowy: gdy brak zmiennej i pliku, Load wygeneruje homie.key
	// obok bazy z ostrzeżeniem w logu. Bez sejfu zapis sekretów jest odrzucany.
	v, err := loadVault(cfg, log, true)
	if err != nil {
		return err
	}
	st := store.New(db).WithVault(v).WithSecretKey(cfg.SecretKey)
	go purgeExpiredLoop(ctx, st, log)
	var mailer mail.Mailer
	if cfg.SMTP.Configured() {
		mailer = mail.NewSMTPClient(mail.Config{
			Host: cfg.SMTP.Host,
			Port: cfg.SMTP.Port,
			User: cfg.SMTP.User,
			Pass: cfg.SMTP.Pass,
			From: cfg.SMTP.From,
		})
	}
	svc, err := auth.NewService(st, auth.Config{
		SessionIdle:      cfg.SessionIdle,
		SessionMax:       cfg.SessionMax,
		InviteTTL:        72 * time.Hour,
		RegistrationOpen: cfg.Registration == config.RegistrationOpen,
		Mailer:           mailer,
		Log:              log,
		Hasher:           auth.DefaultHasher,
	}, nil)
	if err != nil {
		return err
	}
	dist, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		return err
	}
	products := product.New(st, nil)
	planSvc := plan.New(st, st)
	pantrySvc := pantry.New(st, st, products, nil)
	planSvc.SetDoneHook(pantrySvc)
	prepSvc := mealprep.New(st, st, pantrySvc, nil)
	planSvc.SetPortions(prepSvc)
	shoppingSvc := shopping.New(st, st, pantrySvc, products)
	shoppingSvc.SetSessions(st)
	assistantSvc := assistant.NewService(st, products, assistant.NewOpenRouter(&http.Client{Timeout: 60 * time.Second}))
	assistantSvc.SetAudit(st)
	// Sejf dokumentów: szyfrogramy lądują pod FilesDir (katalog files/ trafia do kopii
	// zapasowej), a DEK gospodarstwa szyfruje treść w store — nigdy nie wychodzi poza nią.
	docSvc := documents.New(st, documents.NewFiles(cfg.FilesDir), st, nil)
	docSvc.SetQuota(cfg.FilesQuotaBytes)
	paymentsSvc := finance.New(st, nil)
	remindersSvc := reminders.New(st, nil, log)
	go reminders.NewScheduler(remindersSvc).Run(ctx)
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           httpapi.New(svc, httpapi.Deps{Recipes: recipe.New(st, nil), Products: products, Plan: planSvc, Nutrition: nutrition.New(st, products, nil), Pantry: pantrySvc, MealPrep: prepSvc, Shopping: shoppingSvc, Tasks: tasks.New(st, nil), Payments: paymentsSvc, Assets: assets.New(st, nil), Importer: importer.New(), Assistant: assistantSvc, Documents: docSvc, Calendar: calendar.New(st, nil), Reminders: remindersSvc, HealthCheck: db.PingContext}, cfg, spa.Handler(dist), log).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Info("listening", "addr", cfg.Addr, "mode", cfg.Mode, "db", cfg.DBDriver)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}

// loadVault rozwiązuje KEK: zmienna, plik albo wygenerowany homie.key obok bazy SQLite
// (dla Postgresa — w katalogu roboczym, bo tam nie ma pliku bazy). Gdy allowGenerate
// jest fałszywe, brak klucza to błąd zamiast generowania — odtwarzanie kopii i rotacja
// muszą dostać klucz istniejący.
func loadVault(cfg config.Config, log *slog.Logger, allowGenerate bool) (*vault.Vault, error) {
	keyDir := "."
	if f := config.SQLiteFileFromDSN(cfg.DBDSN); f != "" {
		keyDir = filepath.Dir(f)
	}
	return vault.Load(vault.Options{MasterKey: cfg.MasterKey, MasterKeyFile: cfg.MasterKeyFile, KeyDir: keyDir, AllowGenerate: allowGenerate, Log: log})
}

// runBackup tworzy szyfrowaną kopię zapasową: baza SQLite przez VACUUM INTO + katalog
// plików, tar szyfrowany kluczem wywiedzionym z KEK-a. Postgres nie jest wspierany —
// świadome ograniczenie selfhost (pg_dump pozostaje drogą dla Postgresa).
func runBackup(log *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("backup", flag.ContinueOnError)
	out := fs.String("out", "", "output file path, e.g. /backup/homie-2026-01-01.homiebak (required)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *out == "" {
		return errors.New("backup: --out is required")
	}
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	if cfg.DBDriver != "sqlite" {
		return errors.New("backup: postgres is not supported yet; use pg_dump (see docs/security.md)")
	}
	dbFile := config.SQLiteFileFromDSN(cfg.DBDSN)
	if dbFile == "" {
		return errors.New("backup: HOMIE_DB_DSN does not name a SQLite file")
	}
	v, err := loadVault(cfg, log, true)
	if err != nil {
		return err
	}
	key, err := v.BackupKey()
	if err != nil {
		return err
	}
	db, err := store.Open(cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		return err
	}
	defer db.Close()
	ctx := context.Background()
	st := store.New(db).WithVault(v)
	size, err := backup.Create(ctx, backup.Source{
		DB:       db.DB,
		DBFile:   dbFile,
		FilesDir: cfg.FilesDir,
		Out:      *out,
		Key:      key,
	})
	if err != nil {
		st.InsertAudit(ctx, domain.AuditEvent{ID: auth.NewID(), Type: domain.AuditBackupFailed, Details: auditDetail("err=" + err.Error()), At: time.Now().UTC()})
		return err
	}
	st.InsertAudit(ctx, domain.AuditEvent{ID: auth.NewID(), Type: domain.AuditBackupCreated, Details: fmt.Sprintf("bytes=%d", size), At: time.Now().UTC()})
	log.Info("backup created", "path", *out, "bytes", size)
	return nil
}

// runRestore weryfikuje i rozpakowuje kopię do wskazanego katalogu. Nie nadpisuje
// katalogu danych sam — nadpisanie /data to świadoma, ręczna procedura (docs/security.md).
func runRestore(log *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	out := fs.String("out", "", "target directory, created if missing (required)")
	if err := fs.Parse(reorderFlags(args)); err != nil {
		return err
	}
	if fs.Arg(0) == "" {
		return errors.New("restore: archive path is required")
	}
	if *out == "" {
		return errors.New("restore: --out is required")
	}
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	v, err := loadVault(cfg, log, false)
	if err != nil {
		return err
	}
	key, err := v.BackupKey()
	if err != nil {
		return err
	}
	n, err := backup.Restore(fs.Arg(0), *out, key)
	if err != nil {
		return err
	}
	log.Info("restore complete", "out", *out, "bytes", n)
	fmt.Fprintln(os.Stderr, "Files were verified and unpacked. To replace live data, stop the server, copy the database and files/ into the data directory, then start the server (see docs/security.md).")
	return nil
}

// runKeysRotate przepina gospodarstwa na nowy KEK: rewrap wszystkich DEK-ów w jednej
// transakcji, bez dotykania zaszyfrowanych danych. Stary KEK po tym przestaje działać.
func runKeysRotate(log *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("keys rotate", flag.ContinueOnError)
	newKey := fs.String("new-key", "", "new master key, base64 (32 bytes after decoding)")
	newKeyFile := fs.String("new-key-file", "", "file with the new master key, base64")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if (*newKey == "") == (*newKeyFile == "") {
		return errors.New("keys rotate: exactly one of --new-key or --new-key-file is required")
	}
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	db, err := store.Open(cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		return err
	}
	defer db.Close()
	ctx := context.Background()
	if err := db.Migrate(ctx); err != nil {
		return err
	}
	oldVault, err := loadVault(cfg, log, false)
	if err != nil {
		return err
	}
	newVault, err := vault.Load(vault.Options{MasterKey: *newKey, MasterKeyFile: *newKeyFile})
	if err != nil {
		return err
	}
	st := store.New(db).WithVault(oldVault).WithSecretKey(cfg.SecretKey)
	n, err := st.RotateHouseholdKeys(ctx, oldVault, newVault)
	if err != nil {
		return err
	}
	st.InsertAudit(ctx, domain.AuditEvent{ID: auth.NewID(), Type: domain.AuditKeyRotated, Details: fmt.Sprintf("keys=%d", n), At: time.Now().UTC()})
	log.Info("keys rotated", "households", n)
	fmt.Fprintln(os.Stderr, "Rotation done. Keep the previous master key for a while: backups created before the rotation still need it.")
	fmt.Fprintln(os.Stderr, "Restart the server with the new key (HOMIE_MASTER_KEY or HOMIE_MASTER_KEY_FILE); the old key stops working immediately.")
	return nil
}

// reorderFlags przestawia argumenty tak, żeby flagi po argumencie pozycyjnym także
// działały ("homie restore plik --out katalog" — pakiet flag przestaje parsować na
// pierwszym argumentcie bez myślnika). Wszystkie nasze flagi przyjmują wartość, więc
// token następujący po fladze zawsze jest jej wartością.
func reorderFlags(args []string) []string {
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		if strings.HasPrefix(args[i], "-") {
			flags = append(flags, args[i])
			if !strings.Contains(args[i], "=") && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		positional = append(positional, args[i])
	}
	return append(flags, positional...)
}

// auditDetail skraca treść zdarzenia audytu (komunikaty błędów bywają długie, a kolumna
// ma być zwięzła; kluczy ani sekretów te komunikaty nie zawierają).
func auditDetail(s string) string {
	const max = 200
	if len(s) > max {
		return s[:max]
	}
	return s
}

func purgeExpiredLoop(ctx context.Context, st *store.Store, log *slog.Logger) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case t := <-ticker.C:
			pCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			if err := st.PurgeExpired(pCtx, t); err != nil && ctx.Err() == nil {
				log.Warn("purge expired", "err", err)
			}
			cancel()
		}
	}
}

func generateTempPassword(length int) (string, error) {
	const alphabet = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789!@#$%^&*"
	max := big.NewInt(int64(len(alphabet)))
	b := make([]byte, length)
	for i := range b {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b[i] = alphabet[n.Int64()]
	}
	return string(b), nil
}

func runUsersResetPassword(getenv func(string) string, out io.Writer, login string) error {
	login = strings.ToLower(strings.TrimSpace(login))
	if login == "" {
		return errors.New("users reset-password: login is required")
	}
	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}
	db, err := store.Open(cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		return err
	}
	defer db.Close()
	ctx := context.Background()
	if err := db.Migrate(ctx); err != nil {
		return err
	}
	pw, err := generateTempPassword(16)
	if err != nil {
		return err
	}
	hash, err := auth.DefaultHasher.Hash(pw)
	if err != nil {
		return err
	}
	st := store.New(db)
	uid, err := st.ResetUserPasswordByLogin(ctx, login, hash)
	if err != nil {
		return err
	}
	_ = st.InsertAudit(ctx, domain.AuditEvent{
		ID:      auth.NewID(),
		UserID:  uid,
		Type:    domain.AuditPasswordResetByOperator,
		Details: "login=" + login,
		At:      time.Now().UTC(),
	})
	_, _ = fmt.Fprintf(out, "Temporary password for %s: %s\n", login, pw)
	return nil
}

func runHouseholdsToggle(getenv func(string) string, out io.Writer, id string, disable bool) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errors.New("households: id is required")
	}
	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}
	db, err := store.Open(cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		return err
	}
	defer db.Close()
	ctx := context.Background()
	if err := db.Migrate(ctx); err != nil {
		return err
	}
	st := store.New(db)
	if err := st.SetHouseholdDisabled(ctx, id, disable); err != nil {
		return err
	}
	evType := domain.AuditHouseholdEnabled
	action := "enabled"
	if disable {
		evType = domain.AuditHouseholdDisabled
		action = "disabled"
	}
	_ = st.InsertAudit(ctx, domain.AuditEvent{
		ID:          auth.NewID(),
		HouseholdID: id,
		Type:        evType,
		At:          time.Now().UTC(),
	})
	_, _ = fmt.Fprintf(out, "Household %s %s\n", id, action)
	return nil
}

func runOps(getenv func(string) string, out io.Writer) error {
	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}
	db, err := store.Open(cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		return err
	}
	defer db.Close()
	ctx := context.Background()
	stats, err := store.New(db).OpsStats(ctx)
	if err != nil {
		return err
	}
	var filesBytes int64
	if _, statErr := os.Stat(cfg.FilesDir); statErr == nil {
		if err := filepath.WalkDir(cfg.FilesDir, func(_ string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if !d.IsDir() {
				info, err := d.Info()
				if err != nil {
					return err
				}
				filesBytes += info.Size()
			}
			return nil
		}); err != nil {
			return err
		}
	}
	_, _ = fmt.Fprintf(out, "households_active: %d\nhouseholds_disabled: %d\nusers: %d\npending_registrations: %d\nfiles_bytes: %d\npush_subscriptions: %d\n",
		stats.ActiveHouseholds, stats.DisabledHouseholds, stats.Users, stats.PendingRegistrations, filesBytes, stats.PushSubscriptions)
	return nil
}
