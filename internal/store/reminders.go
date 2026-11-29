package store

import (
	"context"
	"database/sql"

	"mealplan/internal/domain"
)

// ReminderSettings returns the user's reminder settings, or defaults (disabled, hour 8) when absent.
func (s *Store) ReminderSettings(ctx context.Context, userID string) (domain.ReminderSettings, error) {
	out := domain.ReminderSettings{
		UserID:  userID,
		Enabled: false,
		Hour:    domain.DefaultReminderHour,
	}
	var en int
	var updated int64
	err := s.db.QueryRowContext(ctx, s.db.Rebind(
		`SELECT enabled, hour, updated_at FROM reminder_settings WHERE user_id = ?`), userID).
		Scan(&en, &out.Hour, &updated)
	if err == sql.ErrNoRows {
		return out, nil
	}
	if err != nil {
		return domain.ReminderSettings{}, err
	}
	out.Enabled = en != 0
	out.UpdatedAt = fromTS(updated)
	return out, nil
}

// UpsertReminderSettings creates or updates a user's reminder settings.
func (s *Store) UpsertReminderSettings(ctx context.Context, rs domain.ReminderSettings) error {
	return s.exec(ctx, s.db, `
INSERT INTO reminder_settings (user_id, enabled, hour, updated_at)
VALUES (?, ?, ?, ?)
ON CONFLICT (user_id) DO UPDATE SET
    enabled = excluded.enabled,
    hour = excluded.hour,
    updated_at = excluded.updated_at`,
		rs.UserID, b2i(rs.Enabled), rs.Hour, ts(rs.UpdatedAt))
}

// UpsertPushSubscription stores or updates a Web Push subscription keyed by endpoint.
func (s *Store) UpsertPushSubscription(ctx context.Context, sub domain.PushSubscription) error {
	return s.exec(ctx, s.db, `
INSERT INTO push_subscription (id, user_id, endpoint, p256dh, auth, created_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (endpoint) DO UPDATE SET
    user_id = excluded.user_id,
    p256dh = excluded.p256dh,
    auth = excluded.auth,
    created_at = excluded.created_at`,
		sub.ID, sub.UserID, sub.Endpoint, sub.P256dh, sub.Auth, ts(sub.CreatedAt))
}

// DeletePushSubscription removes a user's subscription for the given endpoint; missing rows are a no-op.
func (s *Store) DeletePushSubscription(ctx context.Context, userID, endpoint string) error {
	return s.exec(ctx, s.db, `DELETE FROM push_subscription WHERE user_id = ? AND endpoint = ?`, userID, endpoint)
}

// DeletePushSubscriptionByID removes a subscription by ID (used when push service returns 404/410).
func (s *Store) DeletePushSubscriptionByID(ctx context.Context, id string) error {
	return s.exec(ctx, s.db, `DELETE FROM push_subscription WHERE id = ?`, id)
}

// ListPushSubscriptions returns all push subscriptions belonging to the user.
func (s *Store) ListPushSubscriptions(ctx context.Context, userID string) ([]domain.PushSubscription, error) {
	rows, err := s.db.QueryContext(ctx, s.db.Rebind(
		`SELECT id, user_id, endpoint, p256dh, auth, created_at
		 FROM push_subscription WHERE user_id = ? ORDER BY created_at ASC, id ASC`), userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.PushSubscription
	for rows.Next() {
		var sub domain.PushSubscription
		var created int64
		if err := rows.Scan(&sub.ID, &sub.UserID, &sub.Endpoint, &sub.P256dh, &sub.Auth, &created); err != nil {
			return nil, err
		}
		sub.CreatedAt = fromTS(created)
		out = append(out, sub)
	}
	return out, rows.Err()
}

// HasPushSubscription reports whether the user has at least one registered push subscription.
func (s *Store) HasPushSubscription(ctx context.Context, userID string) (bool, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, s.db.Rebind(`SELECT COUNT(*) FROM push_subscription WHERE user_id = ?`), userID).Scan(&n); err != nil {
		return false, err
	}
	return n > 0, nil
}

// PushKeys returns the singleton VAPID keypair if already generated, or ErrNotFound otherwise.
func (s *Store) PushKeys(ctx context.Context) (domain.PushKeys, error) {
	var k domain.PushKeys
	var created int64
	err := s.db.QueryRowContext(ctx, `SELECT public_key, private_key, created_at FROM push_keys WHERE id = 1`).
		Scan(&k.PublicKey, &k.PrivateKey, &created)
	if err != nil {
		return domain.PushKeys{}, mapErr(err)
	}
	k.CreatedAt = fromTS(created)
	return k, nil
}

// InsertPushKeysIfAbsent stores the singleton VAPID keypair if none exists yet and returns the persisted pair.
func (s *Store) InsertPushKeysIfAbsent(ctx context.Context, candidate domain.PushKeys) (domain.PushKeys, error) {
	if err := s.exec(ctx, s.db, `
INSERT INTO push_keys (id, public_key, private_key, created_at)
VALUES (1, ?, ?, ?)
ON CONFLICT (id) DO NOTHING`,
		candidate.PublicKey, candidate.PrivateKey, ts(candidate.CreatedAt)); err != nil {
		return domain.PushKeys{}, err
	}
	return s.PushKeys(ctx)
}

// EnabledReminderTargetsAtHour lists users (with their household) who enabled reminders at the given hour and have push subscriptions.
func (s *Store) EnabledReminderTargetsAtHour(ctx context.Context, hour int) ([]domain.ReminderTarget, error) {
	rows, err := s.db.QueryContext(ctx, s.db.Rebind(`
SELECT rs.user_id, m.household_id
FROM reminder_settings rs
JOIN membership m ON m.user_id = rs.user_id
WHERE rs.enabled = 1 AND rs.hour = ?
  AND EXISTS (SELECT 1 FROM push_subscription ps WHERE ps.user_id = rs.user_id)
ORDER BY rs.user_id ASC, m.household_id ASC`), hour)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.ReminderTarget
	for rows.Next() {
		var t domain.ReminderTarget
		if err := rows.Scan(&t.UserID, &t.HouseholdID); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ReminderDigestData loads all household items needed to build the daily reminder notification.
// Documents are strictly filtered to non-sensitive (sensitive = 0), matching the calendar feed.
func (s *Store) ReminderDigestData(ctx context.Context, householdID, today, docEndDate string) (domain.ReminderDigestData, error) {
	var out domain.ReminderDigestData

	meals, err := s.calendarMeals(ctx, householdID, today, today)
	if err != nil {
		return domain.ReminderDigestData{}, err
	}
	out.Meals = meals

	tasks, err := s.calendarTasks(ctx, householdID, today, today)
	if err != nil {
		return domain.ReminderDigestData{}, err
	}
	out.TasksDueToday = tasks

	if err := s.db.QueryRowContext(ctx, s.db.Rebind(`
SELECT COUNT(*) FROM task
WHERE household_id = ? AND status = 'open'
  AND due_date IS NOT NULL AND due_date <> '' AND due_date < ?`), householdID, today).
		Scan(&out.OverdueTasksCount); err != nil {
		return domain.ReminderDigestData{}, err
	}

	payments, err := s.calendarPayments(ctx, householdID, today, today)
	if err != nil {
		return domain.ReminderDigestData{}, err
	}
	out.PaymentsDueToday = payments

	if err := s.db.QueryRowContext(ctx, s.db.Rebind(`
SELECT COALESCE(SUM(amount_cents), 0) FROM payment
WHERE household_id = ? AND status = 'pending'
  AND due_date IS NOT NULL AND due_date <> '' AND due_date < ?`), householdID, today).
		Scan(&out.OverduePaymentsCents); err != nil {
		return domain.ReminderDigestData{}, err
	}

	docs, err := s.calendarDocuments(ctx, householdID, today, docEndDate)
	if err != nil {
		return domain.ReminderDigestData{}, err
	}
	out.ExpiringDocuments = docs

	warranties, err := s.calendarAssets(ctx, householdID, today, docEndDate)
	if err != nil {
		return domain.ReminderDigestData{}, err
	}
	out.ExpiringWarranties = warranties

	return out, nil
}
