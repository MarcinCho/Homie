package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"strings"
	"time"

	"mealplan/internal/domain"
)

func newPaymentID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

const paymentCols = `id, household_id, title, direction, amount_cents, category, due_date, recur_interval, recur_unit, status, paid_on, paid_by, notes, created_at, updated_at, created_by`

func scanPayment(r scanner) (domain.Payment, error) {
	var p domain.Payment
	var dueDate, recurUnit, paidOn, paidBy, createdBy sql.NullString
	var recurInterval sql.NullInt64
	var createdAt, updatedAt int64
	if err := r.Scan(
		&p.ID, &p.HouseholdID, &p.Title, &p.Direction, &p.AmountCents, &p.Category,
		&dueDate, &recurInterval, &recurUnit, &p.Status, &paidOn, &paidBy, &p.Notes,
		&createdAt, &updatedAt, &createdBy,
	); err != nil {
		return domain.Payment{}, mapErr(err)
	}
	p.DueDate = nullStrPtr(dueDate)
	if recurInterval.Valid {
		v := int(recurInterval.Int64)
		p.RecurInterval = &v
	}
	p.RecurUnit = nullStrPtr(recurUnit)
	p.PaidOn = nullStrPtr(paidOn)
	p.PaidBy = nullStrPtr(paidBy)
	p.CreatedBy = nullStrPtr(createdBy)
	p.CreatedAt = fromTS(createdAt)
	p.UpdatedAt = fromTS(updatedAt)
	return p, nil
}

func nullStrPtr(s sql.NullString) *string {
	if !s.Valid {
		return nil
	}
	v := s.String
	return &v
}

func strNull(p *string) sql.NullString {
	if p == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *p, Valid: true}
}

func intNull(p *int) sql.NullInt64 {
	if p == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(*p), Valid: true}
}

// CreatePayment inserts a new payment row and returns it with its generated ID.
func (s *Store) CreatePayment(ctx context.Context, p domain.Payment) (domain.Payment, error) {
	if p.ID == "" {
		p.ID = newPaymentID()
	}
	if err := s.insertPayment(ctx, s.db, p); err != nil {
		return domain.Payment{}, err
	}
	return p, nil
}

func (s *Store) insertPayment(ctx context.Context, e execer, p domain.Payment) error {
	return s.exec(ctx, e, `INSERT INTO payment (`+paymentCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.HouseholdID, p.Title, p.Direction, p.AmountCents, p.Category,
		strNull(p.DueDate), intNull(p.RecurInterval), strNull(p.RecurUnit), p.Status,
		strNull(p.PaidOn), strNull(p.PaidBy), p.Notes, ts(p.CreatedAt), ts(p.UpdatedAt), strNull(p.CreatedBy),
	)
}

// PaymentByID returns a single payment belonging to the household, or ErrNotFound.
func (s *Store) PaymentByID(ctx context.Context, householdID, id string) (domain.Payment, error) {
	return scanPayment(s.db.QueryRowContext(ctx,
		s.db.Rebind(`SELECT `+paymentCols+` FROM payment WHERE id = ? AND household_id = ?`),
		id, householdID,
	))
}

// Payments lists payments matching the filter, ordered by due_date ASC NULLS LAST, created_at DESC.
func (s *Store) Payments(ctx context.Context, householdID string, f domain.PaymentFilter) ([]domain.Payment, error) {
	conds := []string{"household_id = ?"}
	args := []any{householdID}

	if f.Overdue {
		conds = append(conds, "status = 'pending'", "due_date IS NOT NULL", "due_date < ?")
		args = append(args, f.Today)
	} else if f.Status != "" && f.Status != "all" {
		conds = append(conds, "status = ?")
		args = append(args, f.Status)
	}
	if f.Direction != "" {
		conds = append(conds, "direction = ?")
		args = append(args, f.Direction)
	}
	if f.Category != "" {
		conds = append(conds, "category = ?")
		args = append(args, f.Category)
	}
	if f.DueBefore != "" {
		conds = append(conds, "due_date IS NOT NULL", "due_date <= ?")
		args = append(args, f.DueBefore)
	}

	q := `SELECT ` + paymentCols + ` FROM payment WHERE ` + strings.Join(conds, " AND ") +
		` ORDER BY CASE WHEN due_date IS NULL THEN 1 ELSE 0 END ASC, due_date ASC, created_at DESC, id ASC`

	rows, err := s.db.QueryContext(ctx, s.db.Rebind(q), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Payment
	for rows.Next() {
		p, err := scanPayment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// UpdatePayment replaces mutable fields of an existing payment in the household.
func (s *Store) UpdatePayment(ctx context.Context, p domain.Payment) error {
	return s.updatePaymentExec(ctx, s.db, p)
}

func (s *Store) updatePaymentExec(ctx context.Context, e execer, p domain.Payment) error {
	res, err := e.ExecContext(ctx, s.db.Rebind(`UPDATE payment
		SET title = ?, direction = ?, amount_cents = ?, category = ?, due_date = ?,
		    recur_interval = ?, recur_unit = ?, status = ?, paid_on = ?, paid_by = ?,
		    notes = ?, updated_at = ?
		WHERE id = ? AND household_id = ?`),
		p.Title, p.Direction, p.AmountCents, p.Category, strNull(p.DueDate),
		intNull(p.RecurInterval), strNull(p.RecurUnit), p.Status, strNull(p.PaidOn), strNull(p.PaidBy),
		p.Notes, ts(p.UpdatedAt), p.ID, p.HouseholdID,
	)
	if err != nil {
		return mapErr(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// CompletePayment updates the payment (typically to paid) and optionally inserts the next recurring
// instance inside a single database transaction.
func (s *Store) CompletePayment(ctx context.Context, updated domain.Payment, next *domain.Payment) (domain.Payment, *domain.Payment, error) {
	var created *domain.Payment
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if err := s.updatePaymentExec(ctx, tx, updated); err != nil {
			return err
		}
		if next != nil {
			cp := *next
			if cp.ID == "" {
				cp.ID = newPaymentID()
			}
			if err := s.insertPayment(ctx, tx, cp); err != nil {
				return err
			}
			created = &cp
		}
		return nil
	})
	if err != nil {
		return domain.Payment{}, nil, err
	}
	return updated, created, nil
}

// DeletePayment removes a payment belonging to the household, or returns ErrNotFound.
func (s *Store) DeletePayment(ctx context.Context, householdID, id string) error {
	res, err := s.db.ExecContext(ctx, s.db.Rebind(`DELETE FROM payment WHERE id = ? AND household_id = ?`), id, householdID)
	if err != nil {
		return mapErr(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// PaymentSummary aggregates paid payments in the given YYYY-MM month (by paid_on).
func (s *Store) PaymentSummary(ctx context.Context, householdID, month string) (domain.PaymentSummary, error) {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return domain.PaymentSummary{}, err
	}
	from := t.Format("2006-01-02")
	to := t.AddDate(0, 1, 0).Format("2006-01-02")

	rows, err := s.db.QueryContext(ctx, s.db.Rebind(`SELECT direction, category, COALESCE(SUM(amount_cents), 0)
		FROM payment
		WHERE household_id = ? AND status = 'paid' AND paid_on IS NOT NULL AND paid_on >= ? AND paid_on < ?
		GROUP BY direction, category`),
		householdID, from, to,
	)
	if err != nil {
		return domain.PaymentSummary{}, err
	}
	defer rows.Close()

	sum := domain.PaymentSummary{ByCategory: map[string]int64{}}
	for rows.Next() {
		var dir, cat string
		var total int64
		if err := rows.Scan(&dir, &cat, &total); err != nil {
			return domain.PaymentSummary{}, err
		}
		switch dir {
		case "in":
			sum.InCents += total
		case "out":
			sum.OutCents += total
			if total > 0 {
				sum.ByCategory[cat] += total
			}
		}
	}
	return sum, rows.Err()
}
