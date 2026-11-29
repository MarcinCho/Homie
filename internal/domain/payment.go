package domain

import "time"

// Payment represents a household income or expense item.
type Payment struct {
	ID            string
	HouseholdID   string
	Title         string
	Direction     string
	AmountCents   int64
	Category      string
	DueDate       *string
	RecurInterval *int
	RecurUnit     *string
	Status        string
	PaidOn        *string
	PaidBy        *string
	Notes         string
	CreatedAt     time.Time
	UpdatedAt     time.Time
	CreatedBy     *string
}

// PaymentFilter restricts the list of payments returned by the store.
type PaymentFilter struct {
	Status    string // pending, paid, skipped, all (empty defaults to pending in service)
	Direction string // optional: out, in
	Category  string // optional
	DueBefore string // optional: YYYY-MM-DD (payments with due_date <= DueBefore)
	Overdue   bool   // true: due_date < Today and status = 'pending'
	Today     string // YYYY-MM-DD, required when Overdue is true
}

// PaymentSummary aggregates paid payments for a single YYYY-MM month.
type PaymentSummary struct {
	InCents    int64
	OutCents   int64
	ByCategory map[string]int64
}
