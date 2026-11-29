package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"mealplan/internal/assistant"
	"mealplan/internal/auth"
	"mealplan/internal/config"
	"mealplan/internal/httpapi"
	"mealplan/internal/importer"
	"mealplan/internal/mealprep"
	"mealplan/internal/nutrition"
	"mealplan/internal/pantry"
	"mealplan/internal/plan"
	"mealplan/internal/product"
	"mealplan/internal/recipe"
	"mealplan/internal/shopping"
	"mealplan/internal/spa"
	"mealplan/internal/store"
	"mealplan/web"
)

func main() {
	healthcheck := flag.Bool("healthcheck", false, "probe local /healthz endpoint and exit")
	flag.Parse()
	if *healthcheck {
		if err := runHealthcheck(os.Getenv("MEALPLAN_ADDR")); err != nil {
			os.Exit(1)
		}
		return
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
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
	st := store.New(db).WithSecretKey(cfg.SecretKey)
	go purgeExpiredLoop(ctx, st, log)
	svc, err := auth.NewService(st, auth.Config{
		SessionIdle: cfg.SessionIdle,
		SessionMax:  cfg.SessionMax,
		InviteTTL:   72 * time.Hour,
		Hasher:      auth.DefaultHasher,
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
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           httpapi.New(svc, httpapi.Deps{Recipes: recipe.New(st, nil), Products: products, Plan: planSvc, Nutrition: nutrition.New(st, products, nil), Pantry: pantrySvc, MealPrep: prepSvc, Shopping: shoppingSvc, Importer: importer.New(), Assistant: assistant.NewService(st, products, assistant.NewOpenRouter(&http.Client{Timeout: 60 * time.Second})), HealthCheck: db.PingContext}, cfg, spa.Handler(dist), log).Handler(),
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
