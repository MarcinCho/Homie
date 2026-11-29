package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"mealplan/internal/domain"
	"mealplan/internal/finance"
)

type paymentJSON struct {
	ID            string       `json:"id"`
	Title         string       `json:"title"`
	Direction     string       `json:"direction"`
	AmountCents   int64        `json:"amount_cents"`
	Category      string       `json:"category"`
	DueDate       *string      `json:"due_date"`
	RecurInterval *int         `json:"recur_interval"`
	RecurUnit     *string      `json:"recur_unit"`
	Status        string       `json:"status"`
	PaidOn        *string      `json:"paid_on"`
	PaidBy        *string      `json:"paid_by"`
	Notes         string       `json:"notes"`
	CreatedAt     time.Time    `json:"created_at"`
	UpdatedAt     time.Time    `json:"updated_at"`
	CreatedBy     *string      `json:"created_by"`
	Next          *paymentJSON `json:"next,omitempty"`
}

func toPaymentJSON(p domain.Payment) paymentJSON {
	return paymentJSON{
		ID:            p.ID,
		Title:         p.Title,
		Direction:     p.Direction,
		AmountCents:   p.AmountCents,
		Category:      p.Category,
		DueDate:       p.DueDate,
		RecurInterval: p.RecurInterval,
		RecurUnit:     p.RecurUnit,
		Status:        p.Status,
		PaidOn:        p.PaidOn,
		PaidBy:        p.PaidBy,
		Notes:         p.Notes,
		CreatedAt:     p.CreatedAt,
		UpdatedAt:     p.UpdatedAt,
		CreatedBy:     p.CreatedBy,
	}
}

type optField[T any] struct {
	finance.Opt[T]
}

func (o *optField[T]) UnmarshalJSON(data []byte) error {
	o.Set = true
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		o.Null = true
		var zero T
		o.Value = zero
		return nil
	}
	o.Null = false
	return json.Unmarshal(data, &o.Value)
}

func (s *Server) handleListPayments(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var overdue bool
	if raw := q.Get("overdue"); raw != "" {
		b, err := strconv.ParseBool(raw)
		if err != nil {
			s.fail(w, r, fmt.Errorf("%w: overdue must be true or false", domain.ErrInvalid))
			return
		}
		overdue = b
	}
	items, err := s.deps.Payments.List(r.Context(), principalFrom(r).HouseholdID, domain.PaymentFilter{
		Status:    q.Get("status"),
		Direction: q.Get("direction"),
		Category:  q.Get("category"),
		DueBefore: q.Get("due_before"),
		Overdue:   overdue,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]paymentJSON, 0, len(items))
	for _, p := range items {
		out = append(out, toPaymentJSON(p))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *Server) handleCreatePayment(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title         string  `json:"title"`
		Direction     string  `json:"direction"`
		AmountCents   int64   `json:"amount_cents"`
		Category      string  `json:"category"`
		DueDate       *string `json:"due_date"`
		RecurInterval *int    `json:"recur_interval"`
		RecurUnit     *string `json:"recur_unit"`
		Notes         string  `json:"notes"`
	}
	if !decode(w, r, &in) {
		return
	}
	pr := principalFrom(r)
	p, err := s.deps.Payments.Create(r.Context(), pr.HouseholdID, pr.UserID, finance.CreateInput{
		Title:         in.Title,
		Direction:     in.Direction,
		AmountCents:   in.AmountCents,
		Category:      in.Category,
		DueDate:       in.DueDate,
		RecurInterval: in.RecurInterval,
		RecurUnit:     in.RecurUnit,
		Notes:         in.Notes,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toPaymentJSON(p))
}

func (s *Server) handleGetPayment(w http.ResponseWriter, r *http.Request) {
	p, err := s.deps.Payments.Get(r.Context(), principalFrom(r).HouseholdID, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toPaymentJSON(p))
}

func (s *Server) handlePatchPayment(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title         optField[string] `json:"title"`
		Direction     optField[string] `json:"direction"`
		AmountCents   optField[int64]  `json:"amount_cents"`
		Category      optField[string] `json:"category"`
		DueDate       optField[string] `json:"due_date"`
		RecurInterval optField[int]    `json:"recur_interval"`
		RecurUnit     optField[string] `json:"recur_unit"`
		Status        optField[string] `json:"status"`
		PaidOn        optField[string] `json:"paid_on"`
		Notes         optField[string] `json:"notes"`
	}
	if !decode(w, r, &in) {
		return
	}
	pr := principalFrom(r)
	res, err := s.deps.Payments.Patch(r.Context(), pr.HouseholdID, pr.UserID, r.PathValue("id"), finance.PatchInput{
		Title:         in.Title.Opt,
		Direction:     in.Direction.Opt,
		AmountCents:   in.AmountCents.Opt,
		Category:      in.Category.Opt,
		DueDate:       in.DueDate.Opt,
		RecurInterval: in.RecurInterval.Opt,
		RecurUnit:     in.RecurUnit.Opt,
		Status:        in.Status.Opt,
		PaidOn:        in.PaidOn.Opt,
		Notes:         in.Notes.Opt,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := toPaymentJSON(res.Payment)
	if res.Next != nil {
		n := toPaymentJSON(*res.Next)
		out.Next = &n
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleDeletePayment(w http.ResponseWriter, r *http.Request) {
	if err := s.deps.Payments.Delete(r.Context(), principalFrom(r).HouseholdID, r.PathValue("id")); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handlePaymentSummary(w http.ResponseWriter, r *http.Request) {
	month := r.URL.Query().Get("month")
	sum, err := s.deps.Payments.Summary(r.Context(), principalFrom(r).HouseholdID, month)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"inCents":    sum.InCents,
		"outCents":   sum.OutCents,
		"byCategory": sum.ByCategory,
	})
}
