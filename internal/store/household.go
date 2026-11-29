package store

import (
	"context"
)

// PortionsPerMeal is the household's default number of portions per meal (2 unless changed).
func (s *Store) PortionsPerMeal(ctx context.Context, householdID string) (int, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, s.db.Rebind(`SELECT portions_per_meal FROM household WHERE id = ?`), householdID).Scan(&n); err != nil {
		return 0, mapErr(err)
	}
	return n, nil
}

// SetPortionsPerMeal changes the household setting; an unknown household is ErrNotFound.
func (s *Store) SetPortionsPerMeal(ctx context.Context, householdID string, n int) error {
	res, err := s.db.ExecContext(ctx, s.db.Rebind(`UPDATE household SET portions_per_meal = ? WHERE id = ?`), n, householdID)
	if err != nil {
		return mapErr(err)
	}
	if c, _ := res.RowsAffected(); c == 0 {
		return ErrNotFound
	}
	return nil
}

// AssistantSettings returns the household's OpenRouter key and model ("" when not set).
// Read transparently upgrades the stored value to enc:v2: (household DEK) when it still
// sits in a legacy format (plaintext or enc:v1:).
func (s *Store) AssistantSettings(ctx context.Context, householdID string) (key, model string, err error) {
	var stored string
	if err := s.db.QueryRowContext(ctx, s.db.Rebind(`SELECT openrouter_key, openrouter_model FROM household WHERE id = ?`), householdID).Scan(&stored, &model); err != nil {
		return "", "", mapErr(err)
	}
	plain, legacy, err := s.openSecret(ctx, householdID, stored)
	if err != nil {
		return "", "", err
	}
	if legacy {
		s.upgradeSecret(ctx, householdID, stored, plain)
	}
	return plain, model, nil
}

// SetAssistantSettings changes the household's OpenRouter key and model; an unknown household is ErrNotFound.
// The key is sealed with the household DEK (enc:v2:); without a vault the call fails instead of
// falling back to plaintext.
func (s *Store) SetAssistantSettings(ctx context.Context, householdID, key, model string) error {
	storedKey, err := s.sealSecret(ctx, householdID, key)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, s.db.Rebind(`UPDATE household SET openrouter_key = ?, openrouter_model = ? WHERE id = ?`), storedKey, model, householdID)
	if err != nil {
		return mapErr(err)
	}
	if c, _ := res.RowsAffected(); c == 0 {
		return ErrNotFound
	}
	return nil
}

// SetHouseholdName renames the household; an unknown household is ErrNotFound.
func (s *Store) SetHouseholdName(ctx context.Context, householdID, name string) error {
	res, err := s.db.ExecContext(ctx, s.db.Rebind(`UPDATE household SET name = ? WHERE id = ?`), name, householdID)
	if err != nil {
		return mapErr(err)
	}
	if c, _ := res.RowsAffected(); c == 0 {
		return ErrNotFound
	}
	return nil
}

// SetHouseholdDisabled toggles a household's disabled flag; an unknown household is ErrNotFound.
func (s *Store) SetHouseholdDisabled(ctx context.Context, householdID string, disabled bool) error {
	val := 0
	if disabled {
		val = 1
	}
	res, err := s.db.ExecContext(ctx, s.db.Rebind(`UPDATE household SET disabled = ? WHERE id = ?`), val, householdID)
	if err != nil {
		return mapErr(err)
	}
	if c, _ := res.RowsAffected(); c == 0 {
		return ErrNotFound
	}
	return nil
}
