package assets_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"mealplan/internal/assets"
	"mealplan/internal/auth"
	"mealplan/internal/domain"
	"mealplan/internal/store"
	"mealplan/internal/store/storetest"
)

type clock struct{ t time.Time }

func (c *clock) Now() time.Time { return c.t }

func strPtr(s string) *string { return &s }
func intPtr(n int) *int       { return &n }
func i64Ptr(n int64) *int64   { return &n }

func setupService(t *testing.T, now time.Time) (*assets.Service, *store.Store, *clock, string, string, string) {
	t.Helper()
	st := store.New(storetest.Open(t))
	clk := &clock{t: now}
	svc := assets.New(st, clk.Now)
	ctx := context.Background()

	if err := st.CreateHouseholdWithAdmin(ctx,
		domain.Household{ID: "hh1", Name: "Dom", CreatedAt: now},
		domain.User{ID: "admin1", Login: "admin", PasswordHash: "h", DisplayName: "Admin", CreatedAt: now},
		false,
	); err != nil {
		t.Fatal(err)
	}
	if err := st.AddMember(ctx,
		domain.User{ID: "mem1", Login: "member", PasswordHash: "h", DisplayName: "Member", CreatedAt: now},
		"hh1", domain.RoleMember,
	); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateHouseholdWithAdmin(ctx,
		domain.Household{ID: "hh2", Name: "Obcy Dom", CreatedAt: now},
		domain.User{ID: "admin2", Login: "admin2", PasswordHash: "h", DisplayName: "Admin2", CreatedAt: now},
		false,
	); err != nil {
		t.Fatal(err)
	}

	return svc, st, clk, "hh1", "admin1", "mem1"
}

func TestWarrantyCalculationAndUserExample(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	svc, _, clk, hhID, adminID, _ := setupService(t, now)
	ctx := context.Background()
	admin := assets.Viewer{HouseholdID: hhID, UserID: adminID, Admin: true}

	// User example: TV bought 2026-12-20, warranty 36 months -> warrantyUntil 2029-12-20.
	tv, err := svc.Create(ctx, admin, assets.CreateInput{
		Name:           "Telewizor",
		Category:       "electronics",
		PurchasedOn:    strPtr("2026-12-20"),
		WarrantyMonths: intPtr(36),
	})
	if err != nil {
		t.Fatalf("Create TV: %v", err)
	}
	if tv.WarrantyUntil == nil || *tv.WarrantyUntil != "2029-12-20" {
		t.Fatalf("expected warrantyUntil 2029-12-20, got %v", tv.WarrantyUntil)
	}
	if tv.WarrantyStatus != assets.WarrantyActive {
		t.Fatalf("expected active status in 2026, got %s", tv.WarrantyStatus)
	}

	// Advance clock to 2029-12-20 (on expiry day -> expiring) and 2029-12-21 (past -> expired).
	clk.t = time.Date(2029, 12, 20, 12, 0, 0, 0, time.UTC)
	gotOnDay, err := svc.Get(ctx, admin, tv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if gotOnDay.WarrantyStatus != assets.WarrantyExpiring {
		t.Fatalf("expected expiring on 2029-12-20, got %s", gotOnDay.WarrantyStatus)
	}
	clk.t = time.Date(2029, 12, 21, 0, 1, 0, 0, time.UTC)
	gotAfter, err := svc.Get(ctx, admin, tv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if gotAfter.WarrantyStatus != assets.WarrantyExpired {
		t.Fatalf("expected expired on 2029-12-21, got %s", gotAfter.WarrantyStatus)
	}

	// Month-end clamping: 2026-01-31 + 1 month -> 2026-02-28.
	clamped, err := svc.Create(ctx, admin, assets.CreateInput{
		Name:           "Młynek",
		PurchasedOn:    strPtr("2026-01-31"),
		WarrantyMonths: intPtr(1),
	})
	if err != nil {
		t.Fatalf("Create clamped: %v", err)
	}
	if *clamped.WarrantyUntil != "2026-02-28" {
		t.Fatalf("expected 2026-02-28, got %s", *clamped.WarrantyUntil)
	}

	// PATCH purchasedOn recalculates warrantyUntil.
	patched, err := svc.Patch(ctx, admin, clamped.ID, assets.PatchInput{
		PurchasedOn: assets.Opt[string]{Set: true, Value: "2024-01-31"},
	})
	if err != nil {
		t.Fatalf("Patch purchasedOn: %v", err)
	}
	if *patched.WarrantyUntil != "2024-02-29" {
		t.Fatalf("expected leap-year 2024-02-29, got %s", *patched.WarrantyUntil)
	}

	// warrantyMonths without purchasedOn -> ErrInvalid.
	if _, err := svc.Create(ctx, admin, assets.CreateInput{
		Name:           "Brak daty",
		WarrantyMonths: intPtr(12),
	}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("expected ErrInvalid for months without purchasedOn, got %v", err)
	}

	// warrantyMonths and warrantyUntil together -> ErrInvalid.
	if _, err := svc.Create(ctx, admin, assets.CreateInput{
		Name:           "Oba naraz",
		PurchasedOn:    strPtr("2026-01-01"),
		WarrantyMonths: intPtr(12),
		WarrantyUntil:  strPtr("2027-01-01"),
	}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("expected ErrInvalid for months+until together, got %v", err)
	}
}

func TestWarrantyStatusBoundaries(t *testing.T) {
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	svc, _, _, hhID, adminID, _ := setupService(t, now)
	ctx := context.Background()
	admin := assets.Viewer{HouseholdID: hhID, UserID: adminID, Admin: true}

	cases := []struct {
		name  string
		until *string
		want  string
	}{
		{"none", nil, assets.WarrantyNone},
		{"expired_yesterday", strPtr("2026-11-28"), assets.WarrantyExpired},
		{"expiring_today", strPtr("2026-11-29"), assets.WarrantyExpiring},
		{"expiring_day30", strPtr("2026-12-29"), assets.WarrantyExpiring},
		{"active_day31", strPtr("2026-12-30"), assets.WarrantyActive},
	}
	for _, tc := range cases {
		got, err := svc.Create(ctx, admin, assets.CreateInput{
			Name:          tc.name,
			WarrantyUntil: tc.until,
		})
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got.WarrantyStatus != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got.WarrantyStatus, tc.want)
		}
	}
}

func TestValidationAndPriceBounds(t *testing.T) {
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	svc, _, _, hhID, adminID, _ := setupService(t, now)
	ctx := context.Background()
	admin := assets.Viewer{HouseholdID: hhID, UserID: adminID, Admin: true}

	// Price bounds: 1 and 100_000_000 OK; 0 and 100_000_001 invalid.
	if _, err := svc.Create(ctx, admin, assets.CreateInput{Name: "Tanio", PriceCents: i64Ptr(1)}); err != nil {
		t.Fatalf("price 1 should pass: %v", err)
	}
	if _, err := svc.Create(ctx, admin, assets.CreateInput{Name: "Drogo", PriceCents: i64Ptr(100_000_000)}); err != nil {
		t.Fatalf("price 100M should pass: %v", err)
	}
	for _, bad := range []int64{0, -5, 100_000_001} {
		if _, err := svc.Create(ctx, admin, assets.CreateInput{Name: "Bad", PriceCents: i64Ptr(bad)}); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("price %d: expected ErrInvalid, got %v", bad, err)
		}
	}

	// Text and enum validation.
	badInputs := []assets.CreateInput{
		{Name: "   "},
		{Name: strings.Repeat("a", 201)},
		{Name: "TV\x00"},
		{Name: "TV", Category: "unknown"},
		{Name: "TV", PurchasedOn: strPtr("2026-02-30")},
		{Name: "TV", SerialNumber: strPtr(strings.Repeat("x", 101))},
		{Name: "TV", Location: strPtr("Salon\x07")},
		{Name: "TV", Notes: strings.Repeat("n", 2001)},
	}
	for i, in := range badInputs {
		if _, err := svc.Create(ctx, admin, in); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("badInputs[%d]: expected ErrInvalid, got %v", i, err)
		}
	}
}

func TestReceiptDocumentLinkingPermissions(t *testing.T) {
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	svc, st, _, hhID, adminID, memID := setupService(t, now)
	ctx := context.Background()
	admin := assets.Viewer{HouseholdID: hhID, UserID: adminID, Admin: true}
	member := assets.Viewer{HouseholdID: hhID, UserID: memID, Admin: false}

	// Seed regular doc, sensitive doc, and foreign doc.
	for _, doc := range []domain.Document{
		{
			ID: "doc-normal", HouseholdID: hhID, Title: "Paragon", Category: "warranty",
			Sensitive: false, OriginalFilename: "p.pdf", ContentType: "application/pdf",
			Size: 10, SHA256: "a", StorageKey: "k1", CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: "doc-sens", HouseholdID: hhID, Title: "Tajny paragon", Category: "warranty",
			Sensitive: true, OriginalFilename: "s.pdf", ContentType: "application/pdf",
			Size: 10, SHA256: "b", StorageKey: "k2", CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: "doc-foreign", HouseholdID: "hh2", Title: "Obcy", Category: "warranty",
			Sensitive: false, OriginalFilename: "f.pdf", ContentType: "application/pdf",
			Size: 10, SHA256: "c", StorageKey: "k3", CreatedAt: now, UpdatedAt: now,
		},
	} {
		if err := st.CreateDocument(ctx, doc); err != nil {
			t.Fatal(err)
		}
	}

	// Member linking regular document -> OK.
	if _, err := svc.Create(ctx, member, assets.CreateInput{
		Name: "Ekspres", ReceiptDocumentID: strPtr("doc-normal"),
	}); err != nil {
		t.Fatalf("member linking normal doc: %v", err)
	}

	// Member linking sensitive document -> ErrForbidden (403).
	if _, err := svc.Create(ctx, member, assets.CreateInput{
		Name: "Sejf", ReceiptDocumentID: strPtr("doc-sens"),
	}); !errors.Is(err, auth.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for member linking sensitive doc, got %v", err)
	}

	// Admin linking sensitive document -> OK.
	if _, err := svc.Create(ctx, admin, assets.CreateInput{
		Name: "Sejf", ReceiptDocumentID: strPtr("doc-sens"),
	}); err != nil {
		t.Fatalf("admin linking sensitive doc: %v", err)
	}

	// Foreign document -> ErrInvalid.
	if _, err := svc.Create(ctx, admin, assets.CreateInput{
		Name: "Obcy", ReceiptDocumentID: strPtr("doc-foreign"),
	}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("expected ErrInvalid for foreign doc, got %v", err)
	}
}
