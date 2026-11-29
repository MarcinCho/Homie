package finance_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"mealplan/internal/domain"
	"mealplan/internal/finance"
	"mealplan/internal/store"
	"mealplan/internal/store/storetest"
)

func strPtr(s string) *string { return &s }
func intPtr(n int) *int       { return &n }

func newTestService(t *testing.T, now time.Time) (*finance.Service, string, string) {
	t.Helper()
	st := store.New(storetest.Open(t))
	ctx := context.Background()
	if err := st.CreateHouseholdWithAdmin(ctx,
		domain.Household{ID: "hh1", Name: "Dom", CreatedAt: now},
		domain.User{ID: "u1", Login: "alice", PasswordHash: "h", DisplayName: "Alice", CreatedAt: now},
		false,
	); err != nil {
		t.Fatal(err)
	}
	svc := finance.New(st, func() time.Time { return now })
	return svc, "hh1", "u1"
}

func TestValidationRejectsBadInputs(t *testing.T) {
	svc, hh, u := newTestService(t, time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC))
	ctx := context.Background()

	cases := []struct {
		name string
		in   finance.CreateInput
	}{
		{"empty title", finance.CreateInput{Title: "   ", Direction: "out", AmountCents: 100}},
		{"control char title", finance.CreateInput{Title: "bad\x00title", Direction: "out", AmountCents: 100}},
		{"missing direction", finance.CreateInput{Title: "Czynsz", AmountCents: 100}},
		{"bad direction", finance.CreateInput{Title: "Czynsz", Direction: "sideways", AmountCents: 100}},
		{"amount zero", finance.CreateInput{Title: "Czynsz", Direction: "out", AmountCents: 0}},
		{"amount negative", finance.CreateInput{Title: "Czynsz", Direction: "out", AmountCents: -5}},
		{"amount too large", finance.CreateInput{Title: "Czynsz", Direction: "out", AmountCents: 100_000_001}},
		{"bad category", finance.CreateInput{Title: "Czynsz", Direction: "out", AmountCents: 100, Category: "food"}},
		{"bad due_date", finance.CreateInput{Title: "Czynsz", Direction: "out", AmountCents: 100, DueDate: strPtr("2026-02-30")}},
		{"half recurrence interval only", finance.CreateInput{Title: "Czynsz", Direction: "out", AmountCents: 100, RecurInterval: intPtr(1)}},
		{"half recurrence unit only", finance.CreateInput{Title: "Czynsz", Direction: "out", AmountCents: 100, RecurUnit: strPtr("month")}},
		{"zero recurrence interval", finance.CreateInput{Title: "Czynsz", Direction: "out", AmountCents: 100, RecurInterval: intPtr(0), RecurUnit: strPtr("month")}},
		{"bad recurrence unit", finance.CreateInput{Title: "Czynsz", Direction: "out", AmountCents: 100, RecurInterval: intPtr(1), RecurUnit: strPtr("week")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.Create(ctx, hh, u, tc.in); !errors.Is(err, domain.ErrInvalid) {
				t.Fatalf("expected ErrInvalid, got %v", err)
			}
		})
	}

	if _, err := svc.Summary(ctx, hh, "2026-13"); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("expected ErrInvalid for bad month, got %v", err)
	}
}

func TestRecurrenceMonthYearAndEndOfMonthClamping(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	svc, hh, u := newTestService(t, now)
	ctx := context.Background()

	// 1. Month clamping on an on-time payment: 2027-01-31 + 1 month -> 2027-02-28
	p1, err := svc.Create(ctx, hh, u, finance.CreateInput{
		Title:         "Czynsz",
		Direction:     "out",
		AmountCents:   200000,
		Category:      "housing",
		DueDate:       strPtr("2027-01-31"),
		RecurInterval: intPtr(1),
		RecurUnit:     strPtr("month"),
	})
	if err != nil {
		t.Fatal(err)
	}
	res1, err := svc.Patch(ctx, hh, u, p1.ID, finance.PatchInput{
		Status: finance.Opt[string]{Set: true, Value: "paid"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res1.Next == nil || res1.Next.DueDate == nil || *res1.Next.DueDate != "2027-02-28" {
		t.Fatalf("expected next due 2027-02-28, got %+v", res1.Next)
	}
	if res1.Payment.PaidOn == nil || *res1.Payment.PaidOn != "2026-11-10" || res1.Payment.PaidBy == nil || *res1.Payment.PaidBy != u {
		t.Fatalf("expected paid_on=2026-11-10 and paid_by=%s, got %+v", u, res1.Payment)
	}

	// 2. Year clamping on a leap day: 2028-02-29 + 1 year -> 2029-02-28
	p2, err := svc.Create(ctx, hh, u, finance.CreateInput{
		Title:         "OC",
		Direction:     "out",
		AmountCents:   120000,
		Category:      "insurance",
		DueDate:       strPtr("2028-02-29"),
		RecurInterval: intPtr(1),
		RecurUnit:     strPtr("year"),
	})
	if err != nil {
		t.Fatal(err)
	}
	res2, err := svc.Patch(ctx, hh, u, p2.ID, finance.PatchInput{
		Status: finance.Opt[string]{Set: true, Value: "paid"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res2.Next == nil || res2.Next.DueDate == nil || *res2.Next.DueDate != "2029-02-28" {
		t.Fatalf("expected next due 2029-02-28, got %+v", res2.Next)
	}

	// 3. No due_date -> next due_date from today (2026-11-10 + 1 month -> 2026-12-10)
	p3, err := svc.Create(ctx, hh, u, finance.CreateInput{
		Title:         "Telefon",
		Direction:     "out",
		AmountCents:   5000,
		RecurInterval: intPtr(1),
		RecurUnit:     strPtr("month"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if p3.Category != "other" {
		t.Fatalf("expected default category 'other', got %q", p3.Category)
	}
	res3, err := svc.Patch(ctx, hh, u, p3.ID, finance.PatchInput{
		Status: finance.Opt[string]{Set: true, Value: "paid"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res3.Next == nil || res3.Next.DueDate == nil || *res3.Next.DueDate != "2026-12-10" {
		t.Fatalf("expected next due 2026-12-10, got %+v", res3.Next)
	}

	// 4. Zaległa pozycja: zapłacona późno liczy następny termin od DZIŚ (max(due, dziś)),
	// nie od zaległej daty — bez kaskady zaległych rat do odklikiwania.
	p4, err := svc.Create(ctx, hh, u, finance.CreateInput{
		Title:         "Zaległy abonament",
		Direction:     "out",
		AmountCents:   4900,
		DueDate:       strPtr("2026-01-31"),
		RecurInterval: intPtr(1),
		RecurUnit:     strPtr("month"),
	})
	if err != nil {
		t.Fatal(err)
	}
	res4, err := svc.Patch(ctx, hh, u, p4.ID, finance.PatchInput{
		Status: finance.Opt[string]{Set: true, Value: "paid"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res4.Next == nil || res4.Next.DueDate == nil || *res4.Next.DueDate != "2026-12-10" {
		t.Fatalf("expected overdue-anchored next due 2026-12-10, got %+v", res4.Next)
	}
}

func TestPaidReopenAndSkipped(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	svc, hh, u := newTestService(t, now)
	ctx := context.Background()

	p, err := svc.Create(ctx, hh, u, finance.CreateInput{
		Title:         "Abonament",
		Direction:     "out",
		AmountCents:   4900,
		Category:      "subscriptions",
		DueDate:       strPtr("2026-11-15"),
		RecurInterval: intPtr(1),
		RecurUnit:     strPtr("month"),
	})
	if err != nil {
		t.Fatal(err)
	}

	// Mark paid with explicit paid_on.
	paid, err := svc.Patch(ctx, hh, u, p.ID, finance.PatchInput{
		Status: finance.Opt[string]{Set: true, Value: "paid"},
		PaidOn: finance.Opt[string]{Set: true, Value: "2026-11-08"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if paid.Payment.PaidOn == nil || *paid.Payment.PaidOn != "2026-11-08" {
		t.Fatalf("expected paid_on 2026-11-08, got %+v", paid.Payment)
	}

	// Reopen (status -> pending) clears paid_on and paid_by.
	reopened, err := svc.Patch(ctx, hh, u, p.ID, finance.PatchInput{
		Status: finance.Opt[string]{Set: true, Value: "pending"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if reopened.Payment.Status != "pending" || reopened.Payment.PaidOn != nil || reopened.Payment.PaidBy != nil {
		t.Fatalf("expected cleared paid_on/paid_by on reopen, got %+v", reopened.Payment)
	}

	// Skipped does not create next instance.
	skipped, err := svc.Patch(ctx, hh, u, p.ID, finance.PatchInput{
		Status: finance.Opt[string]{Set: true, Value: "skipped"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if skipped.Payment.Status != "skipped" || skipped.Next != nil {
		t.Fatalf("expected skipped without next, got %+v", skipped)
	}
}
