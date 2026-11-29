package httpapi_test

import (
	"net/http"
	"testing"
	"time"
)

type assetResp struct {
	ID                string  `json:"id"`
	Name              string  `json:"name"`
	Category          string  `json:"category"`
	PurchasedOn       *string `json:"purchasedOn"`
	PriceCents        *int64  `json:"priceCents"`
	WarrantyMonths    *int    `json:"warrantyMonths"`
	WarrantyUntil     *string `json:"warrantyUntil"`
	WarrantyStatus    string  `json:"warrantyStatus"`
	SerialNumber      *string `json:"serialNumber"`
	Location          *string `json:"location"`
	Notes             string  `json:"notes"`
	ReceiptDocumentID *string `json:"receiptDocumentId"`
	CreatedAt         string  `json:"createdAt"`
	UpdatedAt         string  `json:"updatedAt"`
	CreatedBy         *string `json:"createdBy"`
}

func TestAssetsEndToEnd(t *testing.T) {
	e := newEnv(t)
	e.clock.t = time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	c := e.client(t)
	setup(t, c)
	member := e.memberClient(t, c, "member")
	other := e.secondHouseholdClient(t)

	// Upload a regular and a sensitive receipt document.
	upNorm := c.doMultipart("/api/v1/documents", map[string]string{
		"title": "Paragon TV", "category": "warranty",
	}, "paragon.pdf", pdfContent("normal"))
	if upNorm.Code != http.StatusCreated {
		t.Fatalf("upload normal doc: %d %s", upNorm.Code, upNorm.Body)
	}
	var docNorm struct{ ID string }
	decode(t, upNorm, &docNorm)

	upSens := c.doMultipart("/api/v1/documents", map[string]string{
		"title": "Tajny paragon", "category": "warranty", "sensitive": "true",
	}, "tajny.pdf", pdfContent("secret"))
	if upSens.Code != http.StatusCreated {
		t.Fatalf("upload sensitive doc: %d %s", upSens.Code, upSens.Body)
	}
	var docSens struct{ ID string }
	decode(t, upSens, &docSens)

	// 1. Create TV with warrantyMonths=36 and purchasedOn=2026-12-20.
	rec := c.do("POST", "/api/v1/assets", map[string]any{
		"name":              "Telewizor Samsung 55",
		"category":          "electronics",
		"purchasedOn":       "2026-12-20",
		"priceCents":        349900,
		"warrantyMonths":    36,
		"serialNumber":      "SN-SAM-55",
		"location":          "Salon",
		"notes":             "Gwarancja producenta",
		"receiptDocumentId": docNorm.ID,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create asset: %d %s", rec.Code, rec.Body)
	}
	var tv assetResp
	decode(t, rec, &tv)
	if tv.WarrantyUntil == nil || *tv.WarrantyUntil != "2029-12-20" || tv.WarrantyStatus != "active" {
		t.Fatalf("unexpected TV warranty: until=%v status=%s", tv.WarrantyUntil, tv.WarrantyStatus)
	}

	// 2. Create an asset expiring within 10 days (2026-12-05).
	rec2 := c.do("POST", "/api/v1/assets", map[string]any{
		"name":          "Czajnik",
		"category":      "appliance",
		"warrantyUntil": "2026-12-05",
	})
	if rec2.Code != http.StatusCreated {
		t.Fatalf("create kettle: %d %s", rec2.Code, rec2.Body)
	}
	var kettle assetResp
	decode(t, rec2, &kettle)
	if kettle.WarrantyStatus != "expiring" {
		t.Fatalf("expected kettle status expiring, got %s", kettle.WarrantyStatus)
	}

	// 3. Validation errors -> 422.
	if bad := c.do("POST", "/api/v1/assets", map[string]any{
		"name": "Bad", "purchasedOn": "2026-01-01", "warrantyMonths": 12, "warrantyUntil": "2027-01-01",
	}); bad.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for months+until, got %d %s", bad.Code, bad.Body)
	}
	if bad := c.do("GET", "/api/v1/assets?warranty_expiring_within=abc", nil); bad.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for bad warranty_expiring_within, got %d", bad.Code)
	}

	// 4. Member linking sensitive document -> 403; regular document -> 201.
	if forb := member.do("POST", "/api/v1/assets", map[string]any{
		"name": "Zegarek", "receiptDocumentId": docSens.ID,
	}); forb.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for member linking sensitive doc, got %d %s", forb.Code, forb.Body)
	}
	if ok := member.do("POST", "/api/v1/assets", map[string]any{
		"name": "Toster", "receiptDocumentId": docNorm.ID,
	}); ok.Code != http.StatusCreated {
		t.Fatalf("expected 201 for member linking normal doc, got %d %s", ok.Code, ok.Body)
	}

	// 5. Isolation: other household gets 404 on GET, PATCH, DELETE.
	if r := other.do("GET", "/api/v1/assets/"+tv.ID, nil); r.Code != http.StatusNotFound {
		t.Fatalf("other GET expected 404, got %d", r.Code)
	}
	if r := other.do("PATCH", "/api/v1/assets/"+tv.ID, map[string]any{"name": "Hacked"}); r.Code != http.StatusNotFound {
		t.Fatalf("other PATCH expected 404, got %d", r.Code)
	}
	if r := other.do("DELETE", "/api/v1/assets/"+tv.ID, nil); r.Code != http.StatusNotFound {
		t.Fatalf("other DELETE expected 404, got %d", r.Code)
	}

	// 6. List + filters.
	listRec := c.do("GET", "/api/v1/assets?warranty_expiring_within=10", nil)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list expiring: %d %s", listRec.Code, listRec.Body)
	}
	var listBody struct {
		Items []assetResp `json:"items"`
	}
	decode(t, listRec, &listBody)
	if len(listBody.Items) != 1 || listBody.Items[0].ID != kettle.ID {
		t.Fatalf("expected only kettle in 10-day expiring filter, got %+v", listBody.Items)
	}

	qRec := c.do("GET", "/api/v1/assets?q=sam-55", nil)
	if qRec.Code != http.StatusOK {
		t.Fatalf("list q: %d %s", qRec.Code, qRec.Body)
	}
	decode(t, qRec, &listBody)
	if len(listBody.Items) != 1 || listBody.Items[0].ID != tv.ID {
		t.Fatalf("expected only TV in q=sam-55 filter, got %+v", listBody.Items)
	}

	// 7. PATCH purchasedOn recalculates warrantyUntil; DELETE -> 204.
	patchRec := c.do("PATCH", "/api/v1/assets/"+tv.ID, map[string]any{
		"purchasedOn":    "2026-01-31",
		"warrantyMonths": 1,
	})
	if patchRec.Code != http.StatusOK {
		t.Fatalf("patch TV: %d %s", patchRec.Code, patchRec.Body)
	}
	var patchedTV assetResp
	decode(t, patchRec, &patchedTV)
	if *patchedTV.WarrantyUntil != "2026-02-28" || patchedTV.WarrantyStatus != "expired" {
		t.Fatalf("expected 2026-02-28 expired after patch, got until=%v status=%s", patchedTV.WarrantyUntil, patchedTV.WarrantyStatus)
	}

	if del := c.do("DELETE", "/api/v1/assets/"+kettle.ID, nil); del.Code != http.StatusNoContent {
		t.Fatalf("delete expected 204, got %d %s", del.Code, del.Body)
	}
	if getDel := c.do("GET", "/api/v1/assets/"+kettle.ID, nil); getDel.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after delete, got %d", getDel.Code)
	}
}
