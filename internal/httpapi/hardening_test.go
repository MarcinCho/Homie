package httpapi_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"mealplan/internal/assistant"
	"mealplan/internal/auth"
	"mealplan/internal/config"
	"mealplan/internal/httpapi"
	"mealplan/internal/mealprep"
	"mealplan/internal/nutrition"
	"mealplan/internal/pantry"
	"mealplan/internal/plan"
	"mealplan/internal/product"
	"mealplan/internal/recipe"
	"mealplan/internal/shopping"
	"mealplan/internal/store"
	"mealplan/internal/store/storetest"
)

func TestHealthzEndpoint(t *testing.T) {
	st := store.New(storetest.Open(t)).WithVault(testVault(t))
	clock := &fakeClock{t: time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)}
	svc, err := auth.NewService(st, auth.Config{SessionIdle: time.Hour, SessionMax: 24 * time.Hour, InviteTTL: 72 * time.Hour, Hasher: cheap}, clock.Now)
	if err != nil {
		t.Fatal(err)
	}
	var dbErr atomic.Bool
	products := product.New(st, clock.Now)
	pantrySvc := pantry.New(st, st, products, clock.Now)
	prep := mealprep.New(st, st, pantrySvc, clock.Now)
	srv := httpapi.New(svc, httpapi.Deps{
		Recipes: recipe.New(st, clock.Now), Products: products, Plan: plan.New(st, st),
		Nutrition: nutrition.New(st, products, clock.Now), Pantry: pantrySvc, MealPrep: prep,
		Shopping: shopping.New(st, st, pantrySvc, products), Importer: &fakeImporter{},
		Assistant: assistant.NewService(st, products, &fakeAI{}),
		HealthCheck: func(context.Context) error {
			if dbErr.Load() {
				return errors.New("db down")
			}
			return nil
		},
	}, config.Config{Mode: config.ModeSelfhost}, http.NotFoundHandler(), slog.New(slog.NewTextHandler(io.Discard, nil)))

	h := srv.Handler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/healthz", nil))
	if rec.Code != 200 {
		t.Fatalf("expected 200, got %d %s", rec.Code, rec.Body)
	}

	dbErr.Store(true)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/healthz", nil))
	if rec.Code != 503 {
		t.Fatalf("expected 503, got %d %s", rec.Code, rec.Body)
	}
}

func TestDecodeRejectsTrailingJSON(t *testing.T) {
	e := newEnv(t)
	h := e.srv.Handler()
	req := httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewBufferString(`{"login":"a","password":"b"} {"extra":1}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 400 {
		t.Fatalf("expected 400 for trailing JSON, got %d %s", rec.Code, rec.Body)
	}
}

func TestTrustedProxyClientIP(t *testing.T) {
	st := store.New(storetest.Open(t)).WithVault(testVault(t))
	clock := &fakeClock{t: time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)}
	svc, err := auth.NewService(st, auth.Config{SessionIdle: time.Hour, SessionMax: 24 * time.Hour, InviteTTL: 72 * time.Hour, Hasher: cheap}, clock.Now)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{
		Mode:           config.ModeSelfhost,
		TrustedProxies: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")},
	}
	products := product.New(st, clock.Now)
	pantrySvc := pantry.New(st, st, products, clock.Now)
	srv := httpapi.New(svc, httpapi.Deps{
		Recipes: recipe.New(st, clock.Now), Products: products, Plan: plan.New(st, st),
		Nutrition: nutrition.New(st, products, clock.Now), Pantry: pantrySvc,
		MealPrep: mealprep.New(st, st, pantrySvc, clock.Now),
		Shopping: shopping.New(st, st, pantrySvc, products), Importer: &fakeImporter{},
		Assistant: assistant.NewService(st, products, &fakeAI{}),
	}, cfg, http.NotFoundHandler(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	h := srv.Handler()

	// Untrusted peer spoofing X-Forwarded-For cannot hijack another client's rate-limit bucket,
	// whereas a trusted proxy forwards the real client IP via right-to-left untrusted hop.
	for i := 0; i < 21; i++ {
		req := httptest.NewRequest("GET", "/api/v1/auth/invitations/nope", nil)
		req.Header.Set("X-Forwarded-For", "198.51.100.10, 10.1.2.3")
		req.RemoteAddr = "10.0.0.5:1234"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if i < 20 && rec.Code != 404 {
			t.Fatalf("call %d expected 404, got %d %s", i, rec.Code, rec.Body)
		}
		if i == 20 && rec.Code != 429 {
			t.Fatalf("expected 429 from trusted proxy bucket, got %d %s", rec.Code, rec.Body)
		}
	}

	// Same RemoteAddr proxy, different XFF client IP should NOT be rate-limited.
	req2 := httptest.NewRequest("GET", "/api/v1/auth/invitations/nope", nil)
	req2.Header.Set("X-Forwarded-For", "198.51.100.99, 10.1.2.3")
	req2.RemoteAddr = "10.0.0.5:1234"
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != 404 {
		t.Fatalf("different forwarded IP should have separate bucket (404), got %d %s", rec2.Code, rec2.Body)
	}

	// Untrusted direct peer with spoofed XFF still shares its RemoteAddr bucket.
	for i := 0; i < 21; i++ {
		req := httptest.NewRequest("GET", "/api/v1/auth/invitations/nope", nil)
		req.Header.Set("X-Forwarded-For", "203.0.113."+strconv.Itoa(i+1))
		req.RemoteAddr = "192.0.2.50:5555"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if i < 20 && rec.Code != 404 {
			t.Fatalf("untrusted call %d expected 404, got %d %s", i, rec.Code, rec.Body)
		}
		if i == 20 && rec.Code != 429 {
			t.Fatalf("untrusted peer must ignore XFF and lock on RemoteAddr, got %d %s", rec.Code, rec.Body)
		}
	}
}
