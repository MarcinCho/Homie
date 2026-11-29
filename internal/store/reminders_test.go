package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"mealplan/internal/domain"
	"mealplan/internal/store"
)

func TestReminderSettingsDefaultsAndUpsert(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	seedTwoHouseholds(t, s)

	// No row yet: defaults are disabled=true? No, enabled=false and hour=8.
	got, err := s.ReminderSettings(ctx, "uA")
	if err != nil {
		t.Fatalf("default settings: %v", err)
	}
	if got.Enabled || got.Hour != 8 || got.UserID != "uA" {
		t.Fatalf("unexpected defaults: %+v", got)
	}

	now := time.Date(2026, 11, 29, 8, 0, 0, 0, time.UTC)
	if err := s.UpsertReminderSettings(ctx, domain.ReminderSettings{
		UserID:    "uA",
		Enabled:   true,
		Hour:      19,
		UpdatedAt: now,
	}); err != nil {
		t.Fatalf("upsert settings: %v", err)
	}

	got, err = s.ReminderSettings(ctx, "uA")
	if err != nil {
		t.Fatalf("get settings: %v", err)
	}
	if !got.Enabled || got.Hour != 19 {
		t.Fatalf("unexpected settings: %+v", got)
	}

	// Update existing row.
	if err := s.UpsertReminderSettings(ctx, domain.ReminderSettings{
		UserID:    "uA",
		Enabled:   false,
		Hour:      7,
		UpdatedAt: now.Add(time.Minute),
	}); err != nil {
		t.Fatalf("second upsert: %v", err)
	}
	got, err = s.ReminderSettings(ctx, "uA")
	if err != nil {
		t.Fatalf("get after update: %v", err)
	}
	if got.Enabled || got.Hour != 7 {
		t.Fatalf("unexpected updated settings: %+v", got)
	}
}

func TestPushSubscriptionLifecycleAndIsolation(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	seedTwoHouseholds(t, s)

	now := time.Date(2026, 11, 29, 8, 0, 0, 0, time.UTC)
	sub1 := domain.PushSubscription{
		ID:        "sub1",
		UserID:    "uA",
		Endpoint:  "https://push.example/1",
		P256dh:    "p256-a",
		Auth:      "auth-a",
		CreatedAt: now,
	}
	if err := s.UpsertPushSubscription(ctx, sub1); err != nil {
		t.Fatalf("upsert sub1: %v", err)
	}

	// Upsert same endpoint updates keys.
	sub1Updated := sub1
	sub1Updated.ID = "sub1-new"
	sub1Updated.P256dh = "p256-b"
	sub1Updated.Auth = "auth-b"
	if err := s.UpsertPushSubscription(ctx, sub1Updated); err != nil {
		t.Fatalf("upsert update: %v", err)
	}

	listA, err := s.ListPushSubscriptions(ctx, "uA")
	if err != nil {
		t.Fatalf("list uA: %v", err)
	}
	if len(listA) != 1 || listA[0].P256dh != "p256-b" || listA[0].Auth != "auth-b" {
		t.Fatalf("unexpected uA list: %+v", listA)
	}

	hasA, err := s.HasPushSubscription(ctx, "uA")
	if err != nil || !hasA {
		t.Fatalf("HasPushSubscription uA: %v, err=%v", hasA, err)
	}
	hasB, err := s.HasPushSubscription(ctx, "uB")
	if err != nil || hasB {
		t.Fatalf("HasPushSubscription uB: %v, err=%v", hasB, err)
	}

	// uB cannot delete uA's subscription.
	if err := s.DeletePushSubscription(ctx, "uB", "https://push.example/1"); err != nil {
		t.Fatalf("foreign delete: %v", err)
	}
	listA, _ = s.ListPushSubscriptions(ctx, "uA")
	if len(listA) != 1 {
		t.Fatalf("foreign delete removed uA subscription")
	}

	// uA deletes own subscription; second delete is idempotent.
	if err := s.DeletePushSubscription(ctx, "uA", "https://push.example/1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := s.DeletePushSubscription(ctx, "uA", "https://push.example/1"); err != nil {
		t.Fatalf("idempotent delete: %v", err)
	}
	listA, _ = s.ListPushSubscriptions(ctx, "uA")
	if len(listA) != 0 {
		t.Fatalf("expected 0 subscriptions after delete, got %d", len(listA))
	}
}

func TestPushKeysSingletonStable(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)

	if _, err := s.PushKeys(ctx); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected ErrNotFound before creation, got %v", err)
	}

	now := time.Date(2026, 11, 29, 8, 0, 0, 0, time.UTC)
	k1, err := s.InsertPushKeysIfAbsent(ctx, domain.PushKeys{
		PublicKey:  "pub-1",
		PrivateKey: "priv-1",
		CreatedAt:  now,
	})
	if err != nil {
		t.Fatalf("insert first: %v", err)
	}
	k2, err := s.InsertPushKeysIfAbsent(ctx, domain.PushKeys{
		PublicKey:  "pub-2",
		PrivateKey: "priv-2",
		CreatedAt:  now.Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("insert second: %v", err)
	}
	if k1.PublicKey != "pub-1" || k2.PublicKey != "pub-1" || k2.PrivateKey != "priv-1" {
		t.Fatalf("keys were not stable: k1=%+v k2=%+v", k1, k2)
	}
}

func TestReminderDigestDataExcludesSensitiveDocs(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	seedTwoHouseholds(t, s)

	now := time.Date(2026, 11, 29, 8, 0, 0, 0, time.UTC)
	today := "2026-11-29"
	docEnd := "2026-12-06"

	// Meal with cook
	if err := s.CreateRecipe(ctx, domain.Recipe{
		ID: "r1", HouseholdID: "hA", Title: "Zupa pomidorowa", BaseServings: 2, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.InsertPlanEntry(ctx, domain.PlanEntry{
		ID: "pe1", HouseholdID: "hA", Date: today, Slot: domain.SlotLunch, Kind: domain.EntryMeal,
		RecipeID: "r1", CookUserID: "uA", Servings: 2,
	}); err != nil {
		t.Fatal(err)
	}

	// Open task today + overdue open task + done overdue task (ignored)
	for _, tk := range []domain.Task{
		{ID: "t-today", HouseholdID: "hA", Title: "Odkurzyć", DueDate: today, Priority: domain.TaskPriorityNormal, Category: domain.TaskCategoryChores, Status: domain.TaskStatusOpen, CreatedAt: now, UpdatedAt: now},
		{ID: "t-over", HouseholdID: "hA", Title: "Zaległe", DueDate: "2026-11-27", Priority: domain.TaskPriorityHigh, Category: domain.TaskCategoryOther, Status: domain.TaskStatusOpen, CreatedAt: now, UpdatedAt: now},
		{ID: "t-done", HouseholdID: "hA", Title: "Zrobione", DueDate: "2026-11-26", Priority: domain.TaskPriorityNormal, Category: domain.TaskCategoryOther, Status: domain.TaskStatusDone, CreatedAt: now, UpdatedAt: now},
	} {
		if err := s.InsertTask(ctx, tk); err != nil {
			t.Fatal(err)
		}
	}

	// Pending payment today + overdue pending + paid overdue (ignored)
	dToday := today
	dOver := "2026-11-25"
	dPaid := "2026-11-20"
	for _, pm := range []domain.Payment{
		{ID: "p-today", HouseholdID: "hA", Title: "Internet", Direction: "out", AmountCents: 7900, Category: "subscriptions", DueDate: &dToday, Status: "pending", CreatedAt: now, UpdatedAt: now},
		{ID: "p-over1", HouseholdID: "hA", Title: "Prąd", Direction: "out", AmountCents: 12050, Category: "utilities", DueDate: &dOver, Status: "pending", CreatedAt: now, UpdatedAt: now},
		{ID: "p-paid", HouseholdID: "hA", Title: "Woda", Direction: "out", AmountCents: 9999, Category: "utilities", DueDate: &dPaid, Status: "paid", CreatedAt: now, UpdatedAt: now},
	} {
		if _, err := s.CreatePayment(ctx, pm); err != nil {
			t.Fatal(err)
		}
	}

	// Expiring docs: non-sensitive within 7d, sensitive within 7d (must be excluded!), non-sensitive >7d (excluded)
	for _, doc := range []domain.Document{
		{ID: "d-ok", HouseholdID: "hA", Title: "Przegląd auta", Category: "vehicle", ValidUntil: "2026-12-05", Sensitive: false, OriginalFilename: "ok.pdf", ContentType: "application/pdf", Size: 10, SHA256: "s1", StorageKey: "k1", CreatedAt: now, UpdatedAt: now},
		{ID: "d-sens", HouseholdID: "hA", Title: "Tajny dokument", Category: "identity", ValidUntil: "2026-12-01", Sensitive: true, OriginalFilename: "sens.pdf", ContentType: "application/pdf", Size: 10, SHA256: "s2", StorageKey: "k2", CreatedAt: now, UpdatedAt: now},
		{ID: "d-late", HouseholdID: "hA", Title: "Za miesiąc", Category: "other", ValidUntil: "2026-12-20", Sensitive: false, OriginalFilename: "late.pdf", ContentType: "application/pdf", Size: 10, SHA256: "s3", StorageKey: "k3", CreatedAt: now, UpdatedAt: now},
	} {
		if err := s.CreateDocument(ctx, doc); err != nil {
			t.Fatal(err)
		}
	}

	// Expiring warranties: within 7d (included), past (excluded), >7d (excluded).
	for _, a := range []domain.Asset{
		{ID: "a-ok", HouseholdID: "hA", Name: "Ekspres", Category: "appliance", WarrantyUntil: strPtr("2026-12-05"), CreatedAt: now, UpdatedAt: now},
		{ID: "a-past", HouseholdID: "hA", Name: "Stary TV", Category: "electronics", WarrantyUntil: strPtr("2026-11-20"), CreatedAt: now, UpdatedAt: now},
		{ID: "a-late", HouseholdID: "hA", Name: "Rower", Category: "hobby", WarrantyUntil: strPtr("2026-12-20"), CreatedAt: now, UpdatedAt: now},
	} {
		if err := s.CreateAsset(ctx, a); err != nil {
			t.Fatal(err)
		}
	}

	data, err := s.ReminderDigestData(ctx, "hA", today, docEnd)
	if err != nil {
		t.Fatalf("digest data: %v", err)
	}
	if len(data.Meals) != 1 || data.Meals[0].Title != "Zupa pomidorowa" || data.Meals[0].CookName == "" {
		t.Fatalf("unexpected meals: %+v", data.Meals)
	}
	if len(data.TasksDueToday) != 1 || data.TasksDueToday[0].Title != "Odkurzyć" || data.OverdueTasksCount != 1 {
		t.Fatalf("unexpected tasks: today=%+v overdue=%d", data.TasksDueToday, data.OverdueTasksCount)
	}
	if len(data.PaymentsDueToday) != 1 || data.PaymentsDueToday[0].AmountCents != 7900 || data.OverduePaymentsCents != 12050 {
		t.Fatalf("unexpected payments: today=%+v overdueCents=%d", data.PaymentsDueToday, data.OverduePaymentsCents)
	}
	if len(data.ExpiringDocuments) != 1 || data.ExpiringDocuments[0].Title != "Przegląd auta" {
		t.Fatalf("unexpected docs (sensitive leaked?): %+v", data.ExpiringDocuments)
	}
	if len(data.ExpiringWarranties) != 1 || data.ExpiringWarranties[0].Name != "Ekspres" {
		t.Fatalf("unexpected warranties: %+v", data.ExpiringWarranties)
	}
}
