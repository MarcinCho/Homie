// Package finance implements household payments: one-off and recurring expenses/income,
// completion with next-instance generation, and monthly summaries.
package finance

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"mealplan/internal/domain"
)

const (
	minAmountCents = 1
	maxAmountCents = 100_000_000
	maxTitleLen    = 200
	maxNotesLen    = 2000
	dateLayout     = "2006-01-02"
	monthLayout    = "2006-01"
)

// Repo is the persistence interface required by the finance service.
type Repo interface {
	CreatePayment(ctx context.Context, p domain.Payment) (domain.Payment, error)
	PaymentByID(ctx context.Context, householdID, id string) (domain.Payment, error)
	Payments(ctx context.Context, householdID string, f domain.PaymentFilter) ([]domain.Payment, error)
	UpdatePayment(ctx context.Context, p domain.Payment) error
	CompletePayment(ctx context.Context, updated domain.Payment, next *domain.Payment) (domain.Payment, *domain.Payment, error)
	DeletePayment(ctx context.Context, householdID, id string) error
	PaymentSummary(ctx context.Context, householdID, month string) (domain.PaymentSummary, error)
}

// Service manages household payments.
type Service struct {
	repo Repo
	now  func() time.Time
}

// New creates a finance Service. If now is nil, time.Now is used.
func New(repo Repo, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{repo: repo, now: now}
}

// CreateInput holds fields for creating a new payment.
type CreateInput struct {
	Title         string
	Direction     string
	AmountCents   int64
	Category      string
	DueDate       *string
	RecurInterval *int
	RecurUnit     *string
	Notes         string
}

// Opt represents an optional, nullable field in a PATCH request.
type Opt[T any] struct {
	Set   bool
	Null  bool
	Value T
}

// PatchInput holds partial updates for an existing payment.
type PatchInput struct {
	Title         Opt[string]
	Direction     Opt[string]
	AmountCents   Opt[int64]
	Category      Opt[string]
	DueDate       Opt[string]
	RecurInterval Opt[int]
	RecurUnit     Opt[string]
	Status        Opt[string]
	PaidOn        Opt[string]
	Notes         Opt[string]
}

// PatchResult returns the updated payment and, if a recurring payment was marked paid,
// the newly created next pending instance.
type PatchResult struct {
	Payment domain.Payment
	Next    *domain.Payment
}

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{domain.ErrInvalid}, a...)...)
}

func validDirection(d string) bool {
	return d == "out" || d == "in"
}

func validCategory(c string) bool {
	switch c {
	case "housing", "utilities", "subscriptions", "transport", "health", "insurance", "other":
		return true
	}
	return false
}

func validRecurUnit(u string) bool {
	return u == "month" || u == "year"
}

func validStatus(s string) bool {
	return s == "pending" || s == "paid" || s == "skipped"
}

func parseDate(s string) (time.Time, error) {
	t, err := time.Parse(dateLayout, s)
	if err != nil || t.Format(dateLayout) != s {
		return time.Time{}, invalid("date must be YYYY-MM-DD")
	}
	return t, nil
}

func validateTitle(raw string) (string, error) {
	if domain.HasControl(raw) {
		return "", invalid("title must not contain control characters")
	}
	t := strings.TrimSpace(raw)
	n := utf8.RuneCountInString(t)
	if n < 1 || n > maxTitleLen {
		return "", invalid("title must be 1 to %d characters", maxTitleLen)
	}
	return t, nil
}

func validateNotes(raw string) (string, error) {
	if domain.HasControl(raw) {
		return "", invalid("notes must not contain control characters")
	}
	if utf8.RuneCountInString(raw) > maxNotesLen {
		return "", invalid("notes must be at most %d characters", maxNotesLen)
	}
	return raw, nil
}

func validateAmount(cents int64) error {
	if cents < minAmountCents || cents > maxAmountCents {
		return invalid("amount_cents must be between %d and %d", minAmountCents, maxAmountCents)
	}
	return nil
}

func validateRecurrence(interval *int, unit *string) (*int, *string, error) {
	if interval == nil && (unit == nil || *unit == "") {
		return nil, nil, nil
	}
	if interval == nil || unit == nil || *unit == "" {
		return nil, nil, invalid("recur_interval and recur_unit must both be set or both be null")
	}
	if *interval <= 0 {
		return nil, nil, invalid("recur_interval must be positive")
	}
	if !validRecurUnit(*unit) {
		return nil, nil, invalid("recur_unit must be month or year")
	}
	iv := *interval
	uv := *unit
	return &iv, &uv, nil
}

func optDatePtr(p *string) (*string, error) {
	if p == nil || *p == "" {
		return nil, nil
	}
	if _, err := parseDate(*p); err != nil {
		return nil, err
	}
	v := *p
	return &v, nil
}

// Create validates and persists a new pending payment.
func (s *Service) Create(ctx context.Context, householdID, userID string, in CreateInput) (domain.Payment, error) {
	title, err := validateTitle(in.Title)
	if err != nil {
		return domain.Payment{}, err
	}
	if !validDirection(in.Direction) {
		return domain.Payment{}, invalid("direction must be out or in")
	}
	if err := validateAmount(in.AmountCents); err != nil {
		return domain.Payment{}, err
	}
	cat := in.Category
	if cat == "" {
		cat = "other"
	}
	if !validCategory(cat) {
		return domain.Payment{}, invalid("invalid category")
	}
	due, err := optDatePtr(in.DueDate)
	if err != nil {
		return domain.Payment{}, err
	}
	ri, ru, err := validateRecurrence(in.RecurInterval, in.RecurUnit)
	if err != nil {
		return domain.Payment{}, err
	}
	notes, err := validateNotes(in.Notes)
	if err != nil {
		return domain.Payment{}, err
	}

	now := s.now().UTC()
	var createdBy *string
	if userID != "" {
		u := userID
		createdBy = &u
	}
	p := domain.Payment{
		HouseholdID:   householdID,
		Title:         title,
		Direction:     in.Direction,
		AmountCents:   in.AmountCents,
		Category:      cat,
		DueDate:       due,
		RecurInterval: ri,
		RecurUnit:     ru,
		Status:        "pending",
		Notes:         notes,
		CreatedAt:     now,
		UpdatedAt:     now,
		CreatedBy:     createdBy,
	}
	return s.repo.CreatePayment(ctx, p)
}

// Get returns a single payment belonging to the household.
func (s *Service) Get(ctx context.Context, householdID, id string) (domain.Payment, error) {
	return s.repo.PaymentByID(ctx, householdID, id)
}

// List returns payments matching the filter. Status defaults to "pending".
func (s *Service) List(ctx context.Context, householdID string, f domain.PaymentFilter) ([]domain.Payment, error) {
	if f.Status == "" {
		f.Status = "pending"
	}
	if f.Status != "all" && !validStatus(f.Status) {
		return nil, invalid("status must be pending, paid, skipped or all")
	}
	if f.Direction != "" && !validDirection(f.Direction) {
		return nil, invalid("direction must be out or in")
	}
	if f.Category != "" && !validCategory(f.Category) {
		return nil, invalid("invalid category")
	}
	if f.DueBefore != "" {
		if _, err := parseDate(f.DueBefore); err != nil {
			return nil, err
		}
	}
	if f.Overdue {
		f.Today = s.now().Format(dateLayout)
	}
	return s.repo.Payments(ctx, householdID, f)
}

// Patch updates fields of an existing payment and handles status transitions.
func (s *Service) Patch(ctx context.Context, householdID, userID, id string, in PatchInput) (PatchResult, error) {
	cur, err := s.repo.PaymentByID(ctx, householdID, id)
	if err != nil {
		return PatchResult{}, err
	}
	prevStatus := cur.Status

	if in.Title.Set {
		if in.Title.Null {
			return PatchResult{}, invalid("title cannot be null")
		}
		t, err := validateTitle(in.Title.Value)
		if err != nil {
			return PatchResult{}, err
		}
		cur.Title = t
	}
	if in.Direction.Set {
		if in.Direction.Null || !validDirection(in.Direction.Value) {
			return PatchResult{}, invalid("direction must be out or in")
		}
		cur.Direction = in.Direction.Value
	}
	if in.AmountCents.Set {
		if in.AmountCents.Null {
			return PatchResult{}, invalid("amount_cents cannot be null")
		}
		if err := validateAmount(in.AmountCents.Value); err != nil {
			return PatchResult{}, err
		}
		cur.AmountCents = in.AmountCents.Value
	}
	if in.Category.Set {
		if in.Category.Null || !validCategory(in.Category.Value) {
			return PatchResult{}, invalid("invalid category")
		}
		cur.Category = in.Category.Value
	}
	if in.DueDate.Set {
		if in.DueDate.Null || in.DueDate.Value == "" {
			cur.DueDate = nil
		} else {
			if _, err := parseDate(in.DueDate.Value); err != nil {
				return PatchResult{}, err
			}
			v := in.DueDate.Value
			cur.DueDate = &v
		}
	}
	if in.RecurInterval.Set {
		if in.RecurInterval.Null {
			cur.RecurInterval = nil
		} else {
			v := in.RecurInterval.Value
			cur.RecurInterval = &v
		}
	}
	if in.RecurUnit.Set {
		if in.RecurUnit.Null || in.RecurUnit.Value == "" {
			cur.RecurUnit = nil
		} else {
			v := in.RecurUnit.Value
			cur.RecurUnit = &v
		}
	}
	if in.RecurInterval.Set || in.RecurUnit.Set {
		ri, ru, err := validateRecurrence(cur.RecurInterval, cur.RecurUnit)
		if err != nil {
			return PatchResult{}, err
		}
		cur.RecurInterval = ri
		cur.RecurUnit = ru
	}
	if in.Notes.Set {
		if in.Notes.Null {
			cur.Notes = ""
		} else {
			notes, err := validateNotes(in.Notes.Value)
			if err != nil {
				return PatchResult{}, err
			}
			cur.Notes = notes
		}
	}
	if in.PaidOn.Set {
		if in.PaidOn.Null || in.PaidOn.Value == "" {
			cur.PaidOn = nil
		} else {
			if _, err := parseDate(in.PaidOn.Value); err != nil {
				return PatchResult{}, err
			}
			v := in.PaidOn.Value
			cur.PaidOn = &v
		}
	}
	if in.Status.Set {
		if in.Status.Null || !validStatus(in.Status.Value) {
			return PatchResult{}, invalid("status must be pending, paid or skipped")
		}
		cur.Status = in.Status.Value
	}

	now := s.now().UTC()
	today := s.now().Format(dateLayout)
	cur.UpdatedAt = now

	switch cur.Status {
	case "paid":
		if cur.PaidOn == nil {
			cur.PaidOn = &today
		}
		if prevStatus != "paid" {
			if userID != "" {
				u := userID
				cur.PaidBy = &u
			} else {
				cur.PaidBy = nil
			}
			var next *domain.Payment
			if cur.RecurInterval != nil && cur.RecurUnit != nil {
				nextDue := nextDueDate(cur.DueDate, today, *cur.RecurInterval, *cur.RecurUnit)
				var createdBy *string
				if userID != "" {
					u := userID
					createdBy = &u
				}
				ri := *cur.RecurInterval
				ru := *cur.RecurUnit
				next = &domain.Payment{
					HouseholdID:   cur.HouseholdID,
					Title:         cur.Title,
					Direction:     cur.Direction,
					AmountCents:   cur.AmountCents,
					Category:      cur.Category,
					DueDate:       &nextDue,
					RecurInterval: &ri,
					RecurUnit:     &ru,
					Status:        "pending",
					Notes:         cur.Notes,
					CreatedAt:     now,
					UpdatedAt:     now,
					CreatedBy:     createdBy,
				}
			}
			updated, created, err := s.repo.CompletePayment(ctx, cur, next)
			if err != nil {
				return PatchResult{}, err
			}
			return PatchResult{Payment: updated, Next: created}, nil
		}
		if cur.PaidBy == nil && userID != "" {
			u := userID
			cur.PaidBy = &u
		}
		if err := s.repo.UpdatePayment(ctx, cur); err != nil {
			return PatchResult{}, err
		}
		return PatchResult{Payment: cur}, nil

	case "pending", "skipped":
		cur.PaidOn = nil
		cur.PaidBy = nil
		if err := s.repo.UpdatePayment(ctx, cur); err != nil {
			return PatchResult{}, err
		}
		return PatchResult{Payment: cur}, nil
	}

	return PatchResult{Payment: cur}, nil
}

// Delete removes a payment belonging to the household.
func (s *Service) Delete(ctx context.Context, householdID, id string) error {
	return s.repo.DeletePayment(ctx, householdID, id)
}

// Summary returns the paid income, expenses, and category breakdown for YYYY-MM.
func (s *Service) Summary(ctx context.Context, householdID, month string) (domain.PaymentSummary, error) {
	t, err := time.Parse(monthLayout, month)
	if err != nil || t.Format(monthLayout) != month {
		return domain.PaymentSummary{}, invalid("month must be YYYY-MM")
	}
	return s.repo.PaymentSummary(ctx, householdID, month)
}

// nextDueDate shifts the base date by interval months/years, clamping to the end
// of the month. The base is max(dueDate, today): a recurring payment paid LATE
// anchors the next due date at today (like tasks do), so it does not create a
// cascade of overdue instances the user has to click through one by one.
func nextDueDate(dueDate *string, today string, interval int, unit string) string {
	baseStr := today
	if dueDate != nil && *dueDate != "" && *dueDate > today {
		baseStr = *dueDate
	}
	base, err := time.Parse(dateLayout, baseStr)
	if err != nil {
		base, _ = time.Parse(dateLayout, today)
	}
	months := interval
	if unit == "year" {
		months = interval * 12
	}
	return addMonthsClamped(base, months).Format(dateLayout)
}

func addMonthsClamped(d time.Time, months int) time.Time {
	y, m, day := d.Date()
	total := y*12 + int(m) - 1 + months
	ny := total / 12
	nm := time.Month(total%12 + 1)
	lastDay := time.Date(ny, nm+1, 0, 0, 0, 0, 0, time.UTC).Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(ny, nm, day, 0, 0, 0, 0, time.UTC)
}
