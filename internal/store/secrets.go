// Sekrety gospodarstw: warstwa "envelope" nad vaultem. Sekret (dziś klucz OpenRouter)
// jest szyfrowany DEK-iem gospodarstwa (enc:v2:), a DEK w bazie leży wyłącznie zawinięty
// KEK-iem z sejfu (tabela household_key, tworzony leniwie przy pierwszym użyciu).
// Stare formaty — enc:v1: (globalny HOMIE_SECRET_KEY) i jawny tekst — są czytane
// przejrzyście i przy okazji odczytu podnoszone do enc:v2:.
package store

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"database/sql"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"mealplan/internal/vault"
)

const (
	secretPrefixV1 = "enc:v1:" // stary format: globalny klucz z HOMIE_SECRET_KEY (tylko odczyt)
	secretPrefixV2 = "enc:v2:" // nowy format: DEK gospodarstwa z sejfu
)

// sealSecret szyfruje sekret gospodarstwa jego DEK-iem. Pusty sekret zostaje pusty
// (brak klucza to zamiar, nie dane). Bez sejfu zapis jest odrzucany — serwer zawsze
// ma sejf, więc jawny tekst nie może wrócić do bazy przez pomyłkę.
func (s *Store) sealSecret(ctx context.Context, householdID, plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	dek, err := s.householdDEK(ctx, householdID)
	if err != nil {
		return "", err
	}
	sealed, err := vault.Seal(dek, []byte(plain))
	if err != nil {
		return "", err
	}
	return secretPrefixV2 + base64.StdEncoding.EncodeToString(sealed), nil
}

// openSecret czyta sekret niezależnie od formatu zapisu. Zwraca też informację, czy
// wartość nie leży jeszcze w bieżącym formacie (enc:v2:) — wołający może ją wtedy
// podnieść przy okazji. Błąd oznacza, że odszyfrowanie się nie powiodło.
func (s *Store) openSecret(ctx context.Context, householdID, stored string) (plain string, legacy bool, err error) {
	switch {
	case stored == "":
		return "", false, nil
	case strings.HasPrefix(stored, secretPrefixV2):
		raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, secretPrefixV2))
		if err != nil {
			return "", false, err
		}
		dek, err := s.householdDEK(ctx, householdID)
		if err != nil {
			return "", false, err
		}
		plain, err := vault.Open(dek, raw)
		if err != nil {
			return "", false, err
		}
		return string(plain), false, nil
	case strings.HasPrefix(stored, secretPrefixV1):
		plain, err := decryptWithLegacyKey(stored, s.secretKey)
		if err != nil {
			return "", false, err
		}
		return plain, true, nil
	default:
		// Jawny tekst sprzed szyfrowania: czytamy, flagujemy do podniesienia.
		return stored, true, nil
	}
}

// decryptWithLegacyKey odszyfrowuje blob enc:v1: globalnym kluczem (HOMIE_SECRET_KEY).
func decryptWithLegacyKey(stored string, key []byte) (string, error) {
	if len(key) != 32 {
		return "", errors.New("store: legacy secret key required to read enc:v1 blobs; set HOMIE_SECRET_KEY (or rotate the stored secret)")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, secretPrefixV1))
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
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

// upgradeSecret najlepsi starają się podnieść stary zapis do enc:v2: w miejscu.
// Porównujemy starą wartość w warunku WHERE, żeby nie nadpisać sekretu ustawionego
// równolegle przez kogoś innego; błąd podniesienia nie psuje samego odczytu.
func (s *Store) upgradeSecret(ctx context.Context, householdID, stored, plain string) {
	if plain == "" {
		return
	}
	sealed, err := s.sealSecret(ctx, householdID, plain)
	if err != nil {
		return
	}
	_ = s.exec(ctx, s.db, `UPDATE household SET openrouter_key = ? WHERE id = ? AND openrouter_key = ?`, sealed, householdID, stored)
}

// householdDEK zwraca DEK gospodarstwa, tworząc go przy pierwszym użyciu. W bazie leży
// wyłącznie zawinięty KEK-iem; sam DEK trafia tylko do pamięci procesu.
func (s *Store) householdDEK(ctx context.Context, householdID string) ([]byte, error) {
	if s.vault == nil {
		return nil, errors.New("store: vault required for household secrets")
	}
	var wrapped string
	err := s.db.QueryRowContext(ctx, s.db.Rebind(`SELECT wrapped_dek FROM household_key WHERE household_id = ?`), householdID).Scan(&wrapped)
	if err == nil {
		return s.unwrapDEK(wrapped)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, mapErr(err)
	}
	// Pierwsze użycie: generujemy DEK i zawijamy KEK-iem bieżącego sejfu.
	dek, err := vault.GenerateDEK()
	if err != nil {
		return nil, err
	}
	wrappedRaw, err := s.vault.WrapDEK(dek)
	if err != nil {
		return nil, err
	}
	wrapped = base64.StdEncoding.EncodeToString(wrappedRaw)
	err = s.exec(ctx, s.db, `INSERT INTO household_key (household_id, wrapped_dek, version, created_at) VALUES (?, ?, 1, ?)`,
		householdID, wrapped, time.Now().Unix())
	if errors.Is(err, ErrConflict) {
		// Wyścig dwóch pierwszych użyć: ktoś zdążył wstawić wiersz — czytamy jego klucz.
		if err := s.db.QueryRowContext(ctx, s.db.Rebind(`SELECT wrapped_dek FROM household_key WHERE household_id = ?`), householdID).Scan(&wrapped); err != nil {
			return nil, mapErr(err)
		}
		return s.unwrapDEK(wrapped)
	}
	if err != nil {
		// Naruszenie klucza obcego oznacza nieznane gospodarstwo (spójnie z resztą store).
		if strings.Contains(strings.ToLower(err.Error()), "foreign key") {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return dek, nil
}

// unwrapDEK odwija DEK z bieżącego formatu bazy (base64 nonce || szyfrogram).
func (s *Store) unwrapDEK(wrapped string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(wrapped)
	if err != nil {
		return nil, err
	}
	dek, err := s.vault.UnwrapDEK(raw)
	if err != nil {
		return nil, errors.New("store: cannot unwrap household DEK (wrong or rotated master key?)")
	}
	return dek, nil
}

// SealHousehold szyfruje dane gospodarstwa (dziś treść plików dokumentów) jego DEK-iem.
// To jedyne eksportowane okno na DEK: klucz nie opuszcza store, wołający dostaje gotowy
// szyfrogram (nonce || szyfrogram AES-256-GCM) i sam odpowiada za jego przechowanie.
func (s *Store) SealHousehold(ctx context.Context, householdID string, data []byte) ([]byte, error) {
	dek, err := s.householdDEK(ctx, householdID)
	if err != nil {
		return nil, err
	}
	return vault.Seal(dek, data)
}

// OpenHousehold odszyfrowuje dane zaszyfrowane SealHousehold. Zmiana choć jednego bajtu
// szyfrogramu albo obcy DEK (inne gospodarstwo) daje błąd — tag GCM weryfikuje całość.
func (s *Store) OpenHousehold(ctx context.Context, householdID string, sealed []byte) ([]byte, error) {
	dek, err := s.householdDEK(ctx, householdID)
	if err != nil {
		return nil, err
	}
	return vault.Open(dek, sealed)
}

// RotateHouseholdKeys rewrappuje wszystkie DEK-i gospodarstw z sejfu starego na nowy,
// w jednej transakcji: albo cały zestaw przechodzi na nowy KEK, albo nic. Zwraca liczbę
// przepakowanych kluczy. Zaszyfrowane dane nie zmieniają się przy tym wcale.
func (s *Store) RotateHouseholdKeys(ctx context.Context, oldVault, newVault *vault.Vault) (int, error) {
	if oldVault == nil || newVault == nil {
		return 0, errors.New("store: both vaults are required to rotate keys")
	}
	type row struct {
		id      string
		wrapped string
	}
	var rows []row
	count := 0
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		rs, err := tx.QueryContext(ctx, `SELECT household_id, wrapped_dek FROM household_key`)
		if err != nil {
			return mapErr(err)
		}
		for rs.Next() {
			var r row
			if err := rs.Scan(&r.id, &r.wrapped); err != nil {
				_ = rs.Close()
				return err
			}
			rows = append(rows, r)
		}
		if err := rs.Err(); err != nil {
			_ = rs.Close()
			return err
		}
		_ = rs.Close()
		for _, r := range rows {
			raw, err := base64.StdEncoding.DecodeString(r.wrapped)
			if err != nil {
				return err
			}
			dek, err := oldVault.UnwrapDEK(raw)
			if err != nil {
				return errors.New("store: cannot unwrap a household DEK with the current master key")
			}
			newWrapped, err := newVault.WrapDEK(dek)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, s.db.Rebind(`UPDATE household_key SET wrapped_dek = ? WHERE household_id = ?`),
				base64.StdEncoding.EncodeToString(newWrapped), r.id); err != nil {
				return mapErr(err)
			}
			count++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return count, nil
}
