package httpapi_test

import (
	"net/http"
	"testing"
)

type paymentResp struct {
	ID            string       `json:"id"`
	Title         string       `json:"title"`
	Direction     string       `json:"direction"`
	AmountCents   int64        `json:"amountCents"`
	Category      string       `json:"category"`
	DueDate       *string      `json:"dueDate"`
	RecurInterval *int         `json:"recurInterval"`
	RecurUnit     *string      `json:"recurUnit"`
	Status        string       `json:"status"`
	PaidOn        *string      `json:"paidOn"`
	PaidBy        *string      `json:"paidBy"`
	Notes         string       `json:"notes"`
	Next          *paymentResp `json:"next"`
}

func TestPaymentsEndToEnd(t *testing.T) {
	e := newEnv(t)
	c := e.client(t)
	setup(t, c)
	other := e.secondHouseholdClient(t)

	// 1. Create recurring expense + one-off income + another expense.
	rec := c.do("POST", "/api/v1/payments", map[string]any{
		"title":         "Czynsz",
		"direction":     "out",
		"amountCents":   250000,
		"category":      "housing",
		"dueDate":       "2026-10-25",
		"recurInterval": 1,
		"recurUnit":     "month",
		"notes":         "wspólnota",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create recurring: %d %s", rec.Code, rec.Body)
	}
	var rent paymentResp
	decode(t, rec, &rent)

	// Validation error (missing direction).
	if bad := c.do("POST", "/api/v1/payments", map[string]any{"title": "X", "amountCents": 100}); bad.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d %s", bad.Code, bad.Body)
	}

	// Household isolation: other household gets 404 on GET, PATCH, DELETE.
	if r := other.do("GET", "/api/v1/payments/"+rent.ID, nil); r.Code != http.StatusNotFound {
		t.Fatalf("other GET expected 404, got %d", r.Code)
	}
	if r := other.do("PATCH", "/api/v1/payments/"+rent.ID, map[string]any{"title": "Hacked"}); r.Code != http.StatusNotFound {
		t.Fatalf("other PATCH expected 404, got %d", r.Code)
	}
	if r := other.do("DELETE", "/api/v1/payments/"+rent.ID, nil); r.Code != http.StatusNotFound {
		t.Fatalf("other DELETE expected 404, got %d", r.Code)
	}

	// Overdue filter (clock is 2026-11-01, rent due 2026-10-25).
	rec = c.do("GET", "/api/v1/payments?overdue=true", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list overdue: %d %s", rec.Code, rec.Body)
	}
	var list struct {
		Items []paymentResp `json:"items"`
	}
	decode(t, rec, &list)
	if len(list.Items) != 1 || list.Items[0].ID != rent.ID {
		t.Fatalf("expected 1 overdue item, got %+v", list.Items)
	}

	// PATCH paid with recurrence creates next pending instance.
	rec = c.do("PATCH", "/api/v1/payments/"+rent.ID, map[string]any{
		"status": "paid",
		"paidOn": "2026-10-26",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("patch paid: %d %s", rec.Code, rec.Body)
	}
	var patched paymentResp
	decode(t, rec, &patched)
	// Late payment: the clock is 2026-11-01, rent was due 2026-10-25, so the
	// next instance anchors at TODAY (max(due, today)) -> 2026-12-01.
	if patched.Status != "paid" || patched.PaidOn == nil || *patched.PaidOn != "2026-10-26" || patched.Next == nil || *patched.Next.DueDate != "2026-12-01" {
		t.Fatalf("unexpected patch paid response: %+v", patched)
	}

	// Pay the spawned November rent as well, plus November salary (in) and November electricity (out).
	if r := c.do("PATCH", "/api/v1/payments/"+patched.Next.ID, map[string]any{
		"status": "paid",
		"paidOn": "2026-11-01",
	}); r.Code != http.StatusOK {
		t.Fatalf("pay nov rent: %d %s", r.Code, r.Body)
	}

	rec = c.do("POST", "/api/v1/payments", map[string]any{
		"title":       "Pensja",
		"direction":   "in",
		"amountCents": 800000,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create income: %d %s", rec.Code, rec.Body)
	}
	var salary paymentResp
	decode(t, rec, &salary)
	if r := c.do("PATCH", "/api/v1/payments/"+salary.ID, map[string]any{
		"status": "paid",
		"paidOn": "2026-11-05",
	}); r.Code != http.StatusOK {
		t.Fatalf("pay salary: %d %s", r.Code, r.Body)
	}

	rec = c.do("POST", "/api/v1/payments", map[string]any{
		"title":       "Prąd",
		"direction":   "out",
		"amountCents": 32050,
		"category":    "utilities",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create electricity: %d %s", rec.Code, rec.Body)
	}
	var elec paymentResp
	decode(t, rec, &elec)
	if r := c.do("PATCH", "/api/v1/payments/"+elec.ID, map[string]any{
		"status": "paid",
		"paidOn": "2026-11-06",
	}); r.Code != http.StatusOK {
		t.Fatalf("pay elec: %d %s", r.Code, r.Body)
	}

	// Summary for October 2026: 250000 out (housing), 0 in.
	rec = c.do("GET", "/api/v1/payments/summary?month=2026-10", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("summary oct: %d %s", rec.Code, rec.Body)
	}
	var sumOct struct {
		InCents    int64            `json:"inCents"`
		OutCents   int64            `json:"outCents"`
		ByCategory map[string]int64 `json:"byCategory"`
	}
	decode(t, rec, &sumOct)
	if sumOct.InCents != 0 || sumOct.OutCents != 250000 || sumOct.ByCategory["housing"] != 250000 {
		t.Fatalf("unexpected oct summary: %+v", sumOct)
	}

	// Summary for November 2026: 800000 in, 282050 out (housing: 250000, utilities: 32050).
	rec = c.do("GET", "/api/v1/payments/summary?month=2026-11", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("summary nov: %d %s", rec.Code, rec.Body)
	}
	var sumNov struct {
		InCents    int64            `json:"inCents"`
		OutCents   int64            `json:"outCents"`
		ByCategory map[string]int64 `json:"byCategory"`
	}
	decode(t, rec, &sumNov)
	if sumNov.InCents != 800000 || sumNov.OutCents != 282050 || sumNov.ByCategory["housing"] != 250000 || sumNov.ByCategory["utilities"] != 32050 {
		t.Fatalf("unexpected nov summary: %+v", sumNov)
	}

	// Delete one payment.
	if r := c.do("DELETE", "/api/v1/payments/"+elec.ID, nil); r.Code != http.StatusNoContent {
		t.Fatalf("delete expected 204, got %d", r.Code)
	}
	if r := c.do("GET", "/api/v1/payments/"+elec.ID, nil); r.Code != http.StatusNotFound {
		t.Fatalf("get after delete expected 404, got %d", r.Code)
	}
}
