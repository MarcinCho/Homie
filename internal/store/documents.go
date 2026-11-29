// Dokumenty (Sejf): trwałość metadanych. Każde zapytanie niesie household_id (izolacja
// gospodarstw — obcy zasób to ErrNotFound). Daty i tagi trzymamy jako tekst: NULL oznacza
// „brak daty", tagi są rozdzielane przecinkami (jedno pole, proste wyszukiwanie LIKE).
package store

import (
	"context"
	"database/sql"
	"strings"

	"mealplan/internal/domain"
)

// DocumentFilter (alias) — definicja i dokumentacja filtrów mieszkają w
// internal/domain, żeby pakiet documents nie importował warstwy persystencji;
// alias zostawia odwołania w store bez zmian.
type DocumentFilter = domain.DocumentFilter

// CreateDocument zapisuje nowy wiersz metadanych. StorageKey musi być unikalny.
func (s *Store) CreateDocument(ctx context.Context, d domain.Document) error {
	return s.exec(ctx, s.db, `INSERT INTO document (id, household_id, title, category, issuer, number, issued_on, valid_from, valid_until, notes, tags, sensitive, original_filename, content_type, size, sha256, storage_key, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		d.ID, d.HouseholdID, d.Title, d.Category, d.Issuer, d.Number,
		nullableText(d.IssuedOn), nullableText(d.ValidFrom), nullableText(d.ValidUntil),
		d.Notes, joinTags(d.Tags), b2i(d.Sensitive), d.OriginalFilename, d.ContentType,
		d.Size, d.SHA256, d.StorageKey, nullableText(d.CreatedBy), ts(d.CreatedAt), ts(d.UpdatedAt))
}

// UpdateDocument podmienia metadane (nie plik) dokumentu; obcy albo nieistniejący to ErrNotFound.
func (s *Store) UpdateDocument(ctx context.Context, d domain.Document) error {
	res, err := s.db.ExecContext(ctx, s.db.Rebind(`UPDATE document SET title = ?, category = ?, issuer = ?, number = ?, issued_on = ?, valid_from = ?, valid_until = ?, notes = ?, tags = ?, sensitive = ?, updated_at = ?
		WHERE id = ? AND household_id = ?`),
		d.Title, d.Category, d.Issuer, d.Number,
		nullableText(d.IssuedOn), nullableText(d.ValidFrom), nullableText(d.ValidUntil),
		d.Notes, joinTags(d.Tags), b2i(d.Sensitive), ts(d.UpdatedAt), d.ID, d.HouseholdID)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DocumentByID zwraca metadane dokumentu gospodarstwa. Wiersze innego gospodarstwa są nieosiągalne.
func (s *Store) DocumentByID(ctx context.Context, householdID, id string) (domain.Document, error) {
	var d domain.Document
	var issued, from, until, createdBy, tagsStored sql.NullString
	var sensitive int64
	var created, updated int64
	err := s.db.QueryRowContext(ctx, s.db.Rebind(`SELECT id, household_id, title, category, issuer, number, issued_on, valid_from, valid_until, notes, tags, sensitive, original_filename, content_type, size, sha256, storage_key, created_by, created_at, updated_at
		FROM document WHERE id = ? AND household_id = ?`), id, householdID).
		Scan(&d.ID, &d.HouseholdID, &d.Title, &d.Category, &d.Issuer, &d.Number, &issued, &from, &until,
			&d.Notes, &tagsStored, &sensitive, &d.OriginalFilename, &d.ContentType, &d.Size, &d.SHA256, &d.StorageKey,
			&createdBy, &created, &updated)
	if err != nil {
		return domain.Document{}, mapErr(err)
	}
	d.IssuedOn, d.ValidFrom, d.ValidUntil, d.CreatedBy = issued.String, from.String, until.String, createdBy.String
	d.Sensitive = sensitive != 0
	d.Tags = splitTags(tagsStored.String)
	d.CreatedAt, d.UpdatedAt = fromTS(created), fromTS(updated)
	return d, nil
}

// ListDocuments zwraca dokumenty gospodarstwa posortowane po terminie ważności
// (bez daty na końcu), potem od najnowszych. includeSensitive=false pomija dokumenty
// oznaczone jako wrażliwe (widok członka; administrator dostaje pełną listę).
func (s *Store) ListDocuments(ctx context.Context, householdID string, f DocumentFilter, includeSensitive bool) ([]domain.Document, error) {
	q := `SELECT id, household_id, title, category, issuer, number, issued_on, valid_from, valid_until, notes, tags, sensitive, original_filename, content_type, size, sha256, storage_key, created_by, created_at, updated_at FROM document WHERE household_id = ?`
	var args []any
	args = append(args, householdID)
	if !includeSensitive {
		q += ` AND sensitive = 0`
	}
	if f.Category != "" {
		q += ` AND category = ?`
		args = append(args, f.Category)
	}
	if f.Q != "" {
		// LOWER po obu stronach: LIKE w SQLite nie rozróżnia wielkości liter (ASCII),
		// w Postgresie rozróżnia — LOWER wyrównuje zachowanie obu silników.
		pattern := "%" + escapeLike(strings.ToLower(f.Q)) + "%"
		q += ` AND (LOWER(title) LIKE ? ESCAPE '\' OR LOWER(issuer) LIKE ? ESCAPE '\' OR LOWER(number) LIKE ? ESCAPE '\' OR LOWER(tags) LIKE ? ESCAPE '\')`
		for i := 0; i < 4; i++ {
			args = append(args, pattern)
		}
	}
	if f.ValidUntilFrom != "" {
		q += ` AND valid_until IS NOT NULL AND valid_until >= ?`
		args = append(args, f.ValidUntilFrom)
	}
	if f.ValidUntilTo != "" {
		q += ` AND valid_until IS NOT NULL AND valid_until <= ?`
		args = append(args, f.ValidUntilTo)
	}
	// (valid_until IS NULL) sortuje NULL-e na końcu na obu silnikach (0 przed 1);
	// id DESC jako ostatni klucz daje stabilną kolejność dokumentów z tej samej sekundy.
	q += ` ORDER BY (valid_until IS NULL), valid_until, created_at DESC, id DESC`
	rows, err := s.db.QueryContext(ctx, s.db.Rebind(q), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Document
	for rows.Next() {
		var d domain.Document
		var issued, from, until, createdBy, tagsStored sql.NullString
		var sensitive, created, updated int64
		if err := rows.Scan(&d.ID, &d.HouseholdID, &d.Title, &d.Category, &d.Issuer, &d.Number, &issued, &from, &until,
			&d.Notes, &tagsStored, &sensitive, &d.OriginalFilename, &d.ContentType, &d.Size, &d.SHA256, &d.StorageKey,
			&createdBy, &created, &updated); err != nil {
			return nil, err
		}
		d.IssuedOn, d.ValidFrom, d.ValidUntil, d.CreatedBy = issued.String, from.String, until.String, createdBy.String
		d.Sensitive = sensitive != 0
		d.Tags = splitTags(tagsStored.String)
		d.CreatedAt, d.UpdatedAt = fromTS(created), fromTS(updated)
		out = append(out, d)
	}
	return out, rows.Err()
}

// DeleteDocument usuwa wiersz dokumentu gospodarstwa i zwraca klucz storage (wołający
// usuwa plik); nieistniejący albo obcy dokument to ErrNotFound.
func (s *Store) DeleteDocument(ctx context.Context, householdID, id string) (string, error) {
	var key string
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, s.db.Rebind(`SELECT storage_key FROM document WHERE id = ? AND household_id = ?`), id, householdID).Scan(&key); err != nil {
			return mapErr(err)
		}
		return s.exec(ctx, tx, `DELETE FROM document WHERE id = ? AND household_id = ?`, id, householdID)
	})
	if err != nil {
		return "", err
	}
	return key, nil
}

// HouseholdFilesBytes zwraca sumę rozmiarów dokumentów gospodarstwa (w bajtach).
func (s *Store) HouseholdFilesBytes(ctx context.Context, householdID string) (int64, error) {
	var total int64
	if err := s.db.QueryRowContext(ctx, s.db.Rebind(`SELECT COALESCE(SUM(size), 0) FROM document WHERE household_id = ?`), householdID).Scan(&total); err != nil {
		return 0, mapErr(err)
	}
	return total, nil
}

// nullableText zamienia pusty tekst domeny na SQL NULL (kolumny dat i created_by są nullable).
func nullableText(v string) any {
	if v == "" {
		return nil
	}
	return v
}

// joinTags skleka tagi przecinkami (kolumna tags to jeden tekst).
func joinTags(tags []string) string { return strings.Join(tags, ",") }

// splitTags rozbija kolumnę tags na tagi; pusty tekst oznacza brak tagów.
func splitTags(stored string) []string {
	if stored == "" {
		return []string{}
	}
	return strings.Split(stored, ",")
}

// escapeLike zamienia znaki specjalne LIKE na literały, żeby Q był zwykłym szukaniem tekstu.
func escapeLike(v string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(v)
}
