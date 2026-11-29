package store

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"strings"
)

const secretPrefix = "enc:v1:"

func (s *Store) encryptSecret(plain string) (string, error) {
	if plain == "" || len(s.secretKey) != 32 {
		return plain, nil
	}
	block, err := aes.NewCipher(s.secretKey)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return secretPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

func (s *Store) decryptSecret(stored string) (string, error) {
	if stored == "" || !strings.HasPrefix(stored, secretPrefix) {
		return stored, nil
	}
	if len(s.secretKey) != 32 {
		return "", errors.New("store: secret key required to decrypt stored key")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, secretPrefix))
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(s.secretKey)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("store: malformed encrypted secret")
	}
	nonce, ct := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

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
func (s *Store) AssistantSettings(ctx context.Context, householdID string) (key, model string, err error) {
	if err := s.db.QueryRowContext(ctx, s.db.Rebind(`SELECT openrouter_key, openrouter_model FROM household WHERE id = ?`), householdID).Scan(&key, &model); err != nil {
		return "", "", mapErr(err)
	}
	plain, err := s.decryptSecret(key)
	if err != nil {
		return "", "", err
	}
	return plain, model, nil
}

// SetAssistantSettings changes the household's OpenRouter key and model; an unknown household is ErrNotFound.
func (s *Store) SetAssistantSettings(ctx context.Context, householdID, key, model string) error {
	storedKey, err := s.encryptSecret(key)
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
