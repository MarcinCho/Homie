package store

import (
	"context"
	"time"

	"mealplan/internal/domain"
)

// UpsertCalendarToken stores or replaces the household's iCal token hash.
func (s *Store) UpsertCalendarToken(ctx context.Context, householdID, tokenHash string, now time.Time) error {
	return s.exec(ctx, s.db, `
INSERT INTO calendar_token (household_id, token_hash, created_at)
VALUES (?, ?, ?)
ON CONFLICT (household_id) DO UPDATE SET token_hash = excluded.token_hash, created_at = excluded.created_at`,
		householdID, tokenHash, ts(now))
}

// DeleteCalendarToken removes the household's active iCal token, if any.
func (s *Store) DeleteCalendarToken(ctx context.Context, householdID string) error {
	return s.exec(ctx, s.db, `DELETE FROM calendar_token WHERE household_id = ?`, householdID)
}

// HasCalendarToken reports whether the household currently has an active iCal token.
func (s *Store) HasCalendarToken(ctx context.Context, householdID string) (bool, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, s.db.Rebind(`SELECT COUNT(*) FROM calendar_token WHERE household_id = ?`), householdID).Scan(&n); err != nil {
		return false, err
	}
	return n > 0, nil
}

// HouseholdByCalendarTokenHash resolves a hashed iCal token to its household ID.
func (s *Store) HouseholdByCalendarTokenHash(ctx context.Context, tokenHash string) (string, error) {
	var householdID string
	err := s.db.QueryRowContext(ctx, s.db.Rebind(`SELECT household_id FROM calendar_token WHERE token_hash = ?`), tokenHash).
		Scan(&householdID)
	if err != nil {
		return "", mapErr(err)
	}
	return householdID, nil
}

// CalendarFeedData loads all calendar-visible household items in [fromDate, toDate] (YYYY-MM-DD).
func (s *Store) CalendarFeedData(ctx context.Context, householdID, fromDate, toDate string) (domain.CalendarFeed, error) {
	var feed domain.CalendarFeed

	meals, err := s.calendarMeals(ctx, householdID, fromDate, toDate)
	if err != nil {
		return domain.CalendarFeed{}, err
	}
	feed.Meals = meals

	tasks, err := s.calendarTasks(ctx, householdID, fromDate, toDate)
	if err != nil {
		return domain.CalendarFeed{}, err
	}
	feed.Tasks = tasks

	payments, err := s.calendarPayments(ctx, householdID, fromDate, toDate)
	if err != nil {
		return domain.CalendarFeed{}, err
	}
	feed.Payments = payments

	docs, err := s.calendarDocuments(ctx, householdID, fromDate, toDate)
	if err != nil {
		return domain.CalendarFeed{}, err
	}
	feed.Documents = docs

	assets, err := s.calendarAssets(ctx, householdID, fromDate, toDate)
	if err != nil {
		return domain.CalendarFeed{}, err
	}
	feed.Assets = assets

	return feed, nil
}

func (s *Store) calendarMeals(ctx context.Context, householdID, fromDate, toDate string) ([]domain.CalendarMeal, error) {
	rows, err := s.db.QueryContext(ctx, s.db.Rebind(`
SELECT pe.id, pe.date, pe.slot, pe.kind,
       COALESCE(r.title, ''), pe.free_text, COALESCE(pr.title, ''), COALESCE(fi.label, ''),
       COALESCE(u.display_name, '')
FROM plan_entry pe
LEFT JOIN recipe r ON r.id = pe.recipe_id AND r.household_id = pe.household_id
LEFT JOIN prep_dish pd ON pd.id = pe.prep_dish_id AND pd.household_id = pe.household_id
LEFT JOIN recipe pr ON pr.id = pd.recipe_id AND pr.household_id = pe.household_id
LEFT JOIN freezer_item fi ON fi.id = pe.freezer_item_id AND fi.household_id = pe.household_id
LEFT JOIN app_user u ON u.id = pe.cook_user_id
WHERE pe.household_id = ? AND pe.date >= ? AND pe.date <= ?
ORDER BY pe.date ASC, pe.id ASC`), householdID, fromDate, toDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.CalendarMeal
	for rows.Next() {
		var m domain.CalendarMeal
		var slot, kind, recipeTitle, freeText, prepTitle, freezerLabel string
		if err := rows.Scan(&m.ID, &m.Date, &slot, &kind, &recipeTitle, &freeText, &prepTitle, &freezerLabel, &m.CookName); err != nil {
			return nil, err
		}
		m.Slot = domain.Slot(slot)
		m.Kind = domain.EntryKind(kind)
		switch {
		case recipeTitle != "":
			m.Title = recipeTitle
		case freeText != "":
			m.Title = freeText
		case prepTitle != "":
			m.Title = prepTitle
		case freezerLabel != "":
			m.Title = freezerLabel
		case m.Kind == domain.EntryOut:
			m.Title = "Na mieście"
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) calendarTasks(ctx context.Context, householdID, fromDate, toDate string) ([]domain.CalendarTask, error) {
	rows, err := s.db.QueryContext(ctx, s.db.Rebind(`
SELECT t.id, t.title, t.due_date, COALESCE(u.display_name, '')
FROM task t
LEFT JOIN app_user u ON u.id = t.assignee_id
WHERE t.household_id = ? AND t.status = 'open'
  AND t.due_date IS NOT NULL AND t.due_date <> ''
  AND t.due_date >= ? AND t.due_date <= ?
ORDER BY t.due_date ASC, t.id ASC`), householdID, fromDate, toDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.CalendarTask
	for rows.Next() {
		var t domain.CalendarTask
		if err := rows.Scan(&t.ID, &t.Title, &t.DueDate, &t.AssigneeName); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) calendarPayments(ctx context.Context, householdID, fromDate, toDate string) ([]domain.CalendarPayment, error) {
	rows, err := s.db.QueryContext(ctx, s.db.Rebind(`
SELECT p.id, p.title, p.amount_cents, p.due_date
FROM payment p
WHERE p.household_id = ? AND p.status = 'pending'
  AND p.due_date IS NOT NULL AND p.due_date <> ''
  AND p.due_date >= ? AND p.due_date <= ?
ORDER BY p.due_date ASC, p.id ASC`), householdID, fromDate, toDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.CalendarPayment
	for rows.Next() {
		var p domain.CalendarPayment
		if err := rows.Scan(&p.ID, &p.Title, &p.AmountCents, &p.DueDate); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) calendarDocuments(ctx context.Context, householdID, fromDate, toDate string) ([]domain.CalendarDocument, error) {
	// Strictly non-sensitive documents only (sensitive = 0): the iCal feed is unauthenticated
	// bearer-token access and must never leak sensitive document metadata.
	rows, err := s.db.QueryContext(ctx, s.db.Rebind(`
SELECT d.id, d.title, d.valid_until
FROM document d
WHERE d.household_id = ? AND d.sensitive = 0
  AND d.valid_until IS NOT NULL AND d.valid_until <> ''
  AND d.valid_until >= ? AND d.valid_until <= ?
ORDER BY d.valid_until ASC, d.id ASC`), householdID, fromDate, toDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.CalendarDocument
	for rows.Next() {
		var d domain.CalendarDocument
		if err := rows.Scan(&d.ID, &d.Title, &d.ValidUntil); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) calendarAssets(ctx context.Context, householdID, fromDate, toDate string) ([]domain.CalendarAsset, error) {
	rows, err := s.db.QueryContext(ctx, s.db.Rebind(`
SELECT a.id, a.name, a.warranty_until
FROM asset a
WHERE a.household_id = ?
  AND a.warranty_until IS NOT NULL AND a.warranty_until <> ''
  AND a.warranty_until >= ? AND a.warranty_until <= ?
ORDER BY a.warranty_until ASC, a.id ASC`), householdID, fromDate, toDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.CalendarAsset
	for rows.Next() {
		var a domain.CalendarAsset
		if err := rows.Scan(&a.ID, &a.Name, &a.WarrantyUntil); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
