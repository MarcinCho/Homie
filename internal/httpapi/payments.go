package httpapi

import (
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
	AmountCents   int64        `json:"amountCents"`
	Category      string       `json:"category"`
	DueDate       *string      `json:"dueDate"`
	RecurInterval *int         `json:"recurInterval"`
	RecurUnit     *string      `json:"recurUnit"`
	Status        string       `json:"status"`
	PaidOn        *string      `json:"paidOn"`
	PaidBy        *string      `json:"paidBy"`
	Notes         string       `json:"notes"`
	CreatedAt     time.Time    `json:"createdAt"`
	UpdatedAt     time.Time    `json:"updatedAt"`
	CreatedBy     *string      `json:"createdBy"`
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
		AmountCents   int64   `json:"amountCents"`
		Category      string  `json:"category"`
		DueDate       *string `json:"dueDate"`
		RecurInterval *int    `json:"recurInterval"`
		RecurUnit     *string `json:"recurUnit"`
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
		Title         finance.Opt[string] `json:"title"`
		Direction     finance.Opt[string] `json:"direction"`
		AmountCents   finance.Opt[int64]  `json:"amountCents"`
		Category      finance.Opt[string] `json:"category"`
		DueDate       finance.Opt[string] `json:"dueDate"`
		RecurInterval finance.Opt[int]    `json:"recurInterval"`
		RecurUnit     finance.Opt[string] `json:"recurUnit"`
		Status        finance.Opt[string] `json:"status"`
		PaidOn        finance.Opt[string] `json:"paidOn"`
		Notes         finance.Opt[string] `json:"notes"`
	}
	if !decode(w, r, &in) {
		return
	}
	pr := principalFrom(r)
	res, err := s.deps.Payments.Patch(r.Context(), pr.HouseholdID, pr.UserID, r.PathValue("id"), finance.PatchInput{
		Title:         in.Title,
		Direction:     in.Direction,
		AmountCents:   in.AmountCents,
		Category:      in.Category,
		DueDate:       in.DueDate,
		RecurInterval: in.RecurInterval,
		RecurUnit:     in.RecurUnit,
		Status:        in.Status,
		PaidOn:        in.PaidOn,
		Notes:         in.Notes,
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
