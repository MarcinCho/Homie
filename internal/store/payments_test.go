package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"mealplan/internal/domain"
	"mealplan/internal/store"
	"mealplan/internal/store/storetest"
)

func strPtr(s string) *string { return &s }
func intPtr(n int) *int       { return &n }

func seedPaymentHouseholds(t *testing.T, st *store.Store) (hhA, userA, hhB, userB string) {
	t.Helper()
	ctx := context.Background()
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	if err := st.CreateHouseholdWithAdmin(ctx,
		domain.Household{ID: "hhA", Name: "Dom A", CreatedAt: now},
		domain.User{ID: "uA", Login: "alice", PasswordHash: "h", DisplayName: "Alice", CreatedAt: now},
		false,
	); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateHouseholdWithAdmin(ctx,
		domain.Household{ID: "hhB", Name: "Dom B", CreatedAt: now},
		domain.User{ID: "uB", Login: "bob", PasswordHash: "h", DisplayName: "Bob", CreatedAt: now},
		false,
	); err != nil {
		t.Fatal(err)
	}
	return "hhA", "uA", "hhB", "uB"
}

func TestPaymentsCRUDAndHouseholdIsolation(t *testing.T) {
	st := store.New(storetest.Open(t))
	ctx := context.Background()
	hhA, uA, hhB, _ := seedPaymentHouseholds(t, st)
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)

	created, err := st.CreatePayment(ctx, domain.Payment{
		HouseholdID:   hhA,
		Title:         "Czynsz",
		Direction:     "out",
		AmountCents:   250000,
		Category:      "housing",
		DueDate:       strPtr("2026-11-10"),
		RecurInterval: intPtr(1),
		RecurUnit:     strPtr("month"),
		Status:        "pending",
		Notes:         "przelew",
		CreatedAt:     now,
		UpdatedAt:     now,
		CreatedBy:     &uA,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.ID == "" {
		t.Fatal("expected generated ID")
	}

	got, err := st.PaymentByID(ctx, hhA, created.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Title != "Czynsz" || got.AmountCents != 250000 || *got.DueDate != "2026-11-10" || *got.RecurInterval != 1 || *got.RecurUnit != "month" {
		t.Fatalf("unexpected payment: %+v", got)
	}

	// Isolation: household B cannot read, update, or delete household A's payment.
	if _, err := st.PaymentByID(ctx, hhB, created.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for hhB get, got %v", err)
	}
	listB, err := st.Payments(ctx, hhB, domain.PaymentFilter{Status: "all"})
	if err != nil || len(listB) != 0 {
		t.Fatalf("expected empty list for hhB, got %d err=%v", len(listB), err)
	}
	gotB := got
	gotB.HouseholdID = hhB
	if err := st.UpdatePayment(ctx, gotB); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for hhB update, got %v", err)
	}
	if err := st.DeletePayment(ctx, hhB, created.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for hhB delete, got %v", err)
	}

	// CompletePayment atomically updates current and inserts next.
	got.Status = "paid"
	got.PaidOn = strPtr("2026-11-09")
	got.PaidBy = &uA
	next := domain.Payment{
		HouseholdID:   hhA,
		Title:         got.Title,
		Direction:     got.Direction,
		AmountCents:   got.AmountCents,
		Category:      got.Category,
		DueDate:       strPtr("2026-12-10"),
		RecurInterval: intPtr(1),
		RecurUnit:     strPtr("month"),
		Status:        "pending",
		Notes:         got.Notes,
		CreatedAt:     now.Add(time.Minute),
		UpdatedAt:     now.Add(time.Minute),
		CreatedBy:     &uA,
	}
	updated, spawned, err := st.CompletePayment(ctx, got, &next)
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	if updated.Status != "paid" || spawned == nil || spawned.ID == "" || *spawned.DueDate != "2026-12-10" {
		t.Fatalf("unexpected complete result: updated=%+v spawned=%+v", updated, spawned)
	}

	// Delete works for hhA.
	if err := st.DeletePayment(ctx, hhA, spawned.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := st.PaymentByID(ctx, hhA, spawned.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}

func TestPaymentsFilteringSortingAndSummary(t *testing.T) {
	st := store.New(storetest.Open(t))
	ctx := context.Background()
	hhA, uA, _, _ := seedPaymentHouseholds(t, st)
	t0 := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)

	items := []domain.Payment{
		{HouseholdID: hhA, Title: "Bez terminu starszy", Direction: "out", AmountCents: 1000, Category: "other", Status: "pending", CreatedAt: t0, UpdatedAt: t0, CreatedBy: &uA},
		{HouseholdID: hhA, Title: "Bez terminu nowszy", Direction: "out", AmountCents: 2000, Category: "other", Status: "pending", CreatedAt: t0.Add(time.Hour), UpdatedAt: t0.Add(time.Hour), CreatedBy: &uA},
		{HouseholdID: hhA, Title: "Prąd", Direction: "out", AmountCents: 15000, Category: "utilities", DueDate: strPtr("2026-11-05"), Status: "pending", CreatedAt: t0, UpdatedAt: t0, CreatedBy: &uA},
		{HouseholdID: hhA, Title: "Internet", Direction: "out", AmountCents: 8000, Category: "utilities", DueDate: strPtr("2026-11-20"), Status: "pending", CreatedAt: t0, UpdatedAt: t0, CreatedBy: &uA},
		{HouseholdID: hhA, Title: "Wypłata", Direction: "in", AmountCents: 500000, Category: "other", Status: "paid", PaidOn: strPtr("2026-11-02"), PaidBy: &uA, CreatedAt: t0, UpdatedAt: t0, CreatedBy: &uA},
		{HouseholdID: hhA, Title: "Czynsz listopad", Direction: "out", AmountCents: 200000, Category: "housing", Status: "paid", PaidOn: strPtr("2026-11-03"), PaidBy: &uA, CreatedAt: t0, UpdatedAt: t0, CreatedBy: &uA},
		{HouseholdID: hhA, Title: "Anulowane", Direction: "out", AmountCents: 3000, Category: "subscriptions", Status: "skipped", CreatedAt: t0, UpdatedAt: t0, CreatedBy: &uA},
	}
	for _, p := range items {
		if _, err := st.CreatePayment(ctx, p); err != nil {
			t.Fatalf("seed %s: %v", p.Title, err)
		}
	}

	// Default pending sorting: due_date ASC NULLS LAST, then created_at DESC.
	pending, err := st.Payments(ctx, hhA, domain.PaymentFilter{Status: "pending"})
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 4 {
		t.Fatalf("expected 4 pending, got %d", len(pending))
	}
	wantOrder := []string{"Prąd", "Internet", "Bez terminu nowszy", "Bez terminu starszy"}
	for i, w := range wantOrder {
		if pending[i].Title != w {
			t.Fatalf("order[%d] = %q, want %q", i, pending[i].Title, w)
		}
	}

	// Overdue filter.
	overdue, err := st.Payments(ctx, hhA, domain.PaymentFilter{Overdue: true, Today: "2026-11-10"})
	if err != nil {
		t.Fatal(err)
	}
	if len(overdue) != 1 || overdue[0].Title != "Prąd" {
		t.Fatalf("expected only Prąd overdue, got %+v", overdue)
	}

	// due_before + category filter.
	dueBefore, err := st.Payments(ctx, hhA, domain.PaymentFilter{Status: "pending", Category: "utilities", DueBefore: "2026-11-10"})
	if err != nil {
		t.Fatal(err)
	}
	if len(dueBefore) != 1 || dueBefore[0].Title != "Prąd" {
		t.Fatalf("expected only Prąd due_before, got %+v", dueBefore)
	}

	// Direction filter across all statuses.
	ins, err := st.Payments(ctx, hhA, domain.PaymentFilter{Status: "all", Direction: "in"})
	if err != nil {
		t.Fatal(err)
	}
	if len(ins) != 1 || ins[0].Title != "Wypłata" {
		t.Fatalf("expected only Wypłata, got %+v", ins)
	}

	// Summary for 2026-11.
	sum, err := st.PaymentSummary(ctx, hhA, "2026-11")
	if err != nil {
		t.Fatal(err)
	}
	if sum.InCents != 500000 || sum.OutCents != 200000 || sum.ByCategory["housing"] != 200000 {
		t.Fatalf("unexpected summary: %+v", sum)
	}
}
