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

func i64Ptr(v int64) *int64 { return &v }

func TestAssetsCRUDAndHouseholdIsolation(t *testing.T) {
	st := store.New(storetest.Open(t))
	ctx := context.Background()
	hhA, uA, hhB, _ := seedPaymentHouseholds(t, st)
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)

	a := domain.Asset{
		ID:             "asset-1",
		HouseholdID:    hhA,
		Name:           "Telewizor Samsung 55",
		Category:       "electronics",
		PurchasedOn:    strPtr("2026-12-20"),
		PriceCents:     i64Ptr(349900),
		WarrantyMonths: intPtr(36),
		WarrantyUntil:  strPtr("2029-12-20"),
		SerialNumber:   strPtr("SN-TV-001"),
		Location:       strPtr("Salon"),
		Notes:          "Kupiony w promocji",
		CreatedAt:      now,
		UpdatedAt:      now,
		CreatedBy:      &uA,
	}
	if err := st.CreateAsset(ctx, a); err != nil {
		t.Fatalf("CreateAsset: %v", err)
	}

	got, err := st.AssetByID(ctx, hhA, "asset-1")
	if err != nil {
		t.Fatalf("AssetByID: %v", err)
	}
	if got.Name != a.Name || got.Category != "electronics" || *got.PriceCents != 349900 || *got.WarrantyMonths != 36 || *got.WarrantyUntil != "2029-12-20" {
		t.Fatalf("unexpected asset: %+v", got)
	}

	// Isolation: household B cannot read, update, list, or delete household A's asset.
	if _, err := st.AssetByID(ctx, hhB, "asset-1"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for foreign household get, got %v", err)
	}
	listB, err := st.ListAssets(ctx, hhB, domain.AssetFilter{})
	if err != nil || len(listB) != 0 {
		t.Fatalf("expected empty list for hhB, got %d err=%v", len(listB), err)
	}
	foreignUpdate := got
	foreignUpdate.HouseholdID = hhB
	if err := st.UpdateAsset(ctx, foreignUpdate); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for foreign update, got %v", err)
	}
	if err := st.DeleteAsset(ctx, hhB, "asset-1"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for foreign delete, got %v", err)
	}

	// Update in household A.
	got.Name = "Telewizor Samsung 65"
	got.Location = strPtr("Sypialnia")
	got.UpdatedAt = now.Add(time.Minute)
	if err := st.UpdateAsset(ctx, got); err != nil {
		t.Fatalf("UpdateAsset: %v", err)
	}
	got2, err := st.AssetByID(ctx, hhA, "asset-1")
	if err != nil {
		t.Fatalf("AssetByID after update: %v", err)
	}
	if got2.Name != "Telewizor Samsung 65" || *got2.Location != "Sypialnia" {
		t.Fatalf("unexpected updated asset: %+v", got2)
	}

	// Delete in household A.
	if err := st.DeleteAsset(ctx, hhA, "asset-1"); err != nil {
		t.Fatalf("DeleteAsset: %v", err)
	}
	if _, err := st.AssetByID(ctx, hhA, "asset-1"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}

func TestAssetsFilteringSortingAndReceiptSetNull(t *testing.T) {
	st := store.New(storetest.Open(t))
	ctx := context.Background()
	hhA, uA, _, _ := seedPaymentHouseholds(t, st)
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)

	// Create a receipt document and link it.
	if err := st.CreateDocument(ctx, domain.Document{
		ID:               "doc-rcpt",
		HouseholdID:      hhA,
		Title:            "Paragon pralka",
		Category:         "warranty",
		OriginalFilename: "paragon.pdf",
		ContentType:      "application/pdf",
		Size:             128,
		SHA256:           "abc",
		StorageKey:       "key-1",
		CreatedBy:        uA,
		CreatedAt:        now,
		UpdatedAt:        now,
	}); err != nil {
		t.Fatalf("CreateDocument: %v", err)
	}

	items := []domain.Asset{
		{
			ID:                "a1",
			HouseholdID:       hhA,
			Name:              "Pralka Bosch",
			Category:          "appliance",
			WarrantyUntil:     strPtr("2026-12-10"),
			SerialNumber:      strPtr("BOSCH-100%"),
			ReceiptDocumentID: strPtr("doc-rcpt"),
			CreatedAt:         now.Add(2 * time.Second),
			UpdatedAt:         now,
		},
		{
			ID:            "a2",
			HouseholdID:   hhA,
			Name:          "Biurko",
			Category:      "furniture",
			WarrantyUntil: strPtr("2027-05-01"),
			CreatedAt:     now.Add(5 * time.Second),
			UpdatedAt:     now,
		},
		{
			ID:          "a3",
			HouseholdID: hhA,
			Name:        "Biurko",
			Category:    "furniture",
			CreatedAt:   now.Add(1 * time.Second),
			UpdatedAt:   now,
		},
		{
			ID:            "a4",
			HouseholdID:   hhA,
			Name:          "Kosiarka",
			Category:      "garden",
			WarrantyUntil: strPtr("2026-11-20"),
			SerialNumber:  strPtr("GARDEN-XYZ"),
			CreatedAt:     now,
			UpdatedAt:     now,
		},
	}
	for _, a := range items {
		if err := st.CreateAsset(ctx, a); err != nil {
			t.Fatalf("CreateAsset %s: %v", a.ID, err)
		}
	}

	// Default list: sorted by name ASC, then created_at ASC.
	all, err := st.ListAssets(ctx, hhA, domain.AssetFilter{})
	if err != nil {
		t.Fatalf("ListAssets: %v", err)
	}
	if len(all) != 4 {
		t.Fatalf("expected 4 assets, got %d", len(all))
	}
	wantOrder := []string{"a3", "a2", "a4", "a1"} // Biurko(t+1s), Biurko(t+5s), Kosiarka, Pralka Bosch
	for i, w := range wantOrder {
		if all[i].ID != w {
			t.Fatalf("order[%d] = %s, want %s", i, all[i].ID, w)
		}
	}

	// Filter by category.
	byCat, err := st.ListAssets(ctx, hhA, domain.AssetFilter{Category: "furniture"})
	if err != nil || len(byCat) != 2 {
		t.Fatalf("category filter: len=%d err=%v", len(byCat), err)
	}

	// Filter by q (name + serial_number, case-insensitive, LIKE escaping).
	byQName, err := st.ListAssets(ctx, hhA, domain.AssetFilter{Q: "pralka"})
	if err != nil || len(byQName) != 1 || byQName[0].ID != "a1" {
		t.Fatalf("q name filter: %+v err=%v", byQName, err)
	}
	byQSerial, err := st.ListAssets(ctx, hhA, domain.AssetFilter{Q: "xyz"})
	if err != nil || len(byQSerial) != 1 || byQSerial[0].ID != "a4" {
		t.Fatalf("q serial filter: %+v err=%v", byQSerial, err)
	}
	byQPercent, err := st.ListAssets(ctx, hhA, domain.AssetFilter{Q: "100%"})
	if err != nil || len(byQPercent) != 1 || byQPercent[0].ID != "a1" {
		t.Fatalf("q percent escape filter: %+v err=%v", byQPercent, err)
	}

	// Filter by warranty_expiring window [2026-11-29, 2026-12-29].
	expiring, err := st.ListAssets(ctx, hhA, domain.AssetFilter{
		WarrantyExpiringFrom: "2026-11-29",
		WarrantyExpiringTo:   "2026-12-29",
	})
	if err != nil || len(expiring) != 1 || expiring[0].ID != "a1" {
		t.Fatalf("warranty window filter: %+v err=%v", expiring, err)
	}

	// Deleting receipt document sets receipt_document_id to NULL on asset.
	if _, err := st.DeleteDocument(ctx, hhA, "doc-rcpt"); err != nil {
		t.Fatalf("DeleteDocument: %v", err)
	}
	a1After, err := st.AssetByID(ctx, hhA, "a1")
	if err != nil {
		t.Fatalf("AssetByID after doc delete: %v", err)
	}
	if a1After.ReceiptDocumentID != nil {
		t.Fatalf("expected receipt_document_id nil after document deletion, got %v", *a1After.ReceiptDocumentID)
	}
}
