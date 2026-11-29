package store

import (
	"context"
	"database/sql"
	"strings"

	"mealplan/internal/domain"
)

const assetCols = `id, household_id, name, category, purchased_on, price_cents, warranty_months,
	warranty_until, serial_number, location, notes, receipt_document_id, created_at, updated_at, created_by`

func scanAsset(r scanner) (domain.Asset, error) {
	var a domain.Asset
	var purchasedOn, warrantyUntil, serialNumber, location, receiptDocID, createdBy sql.NullString
	var priceCents, warrantyMonths sql.NullInt64
	var createdAt, updatedAt int64

	if err := r.Scan(
		&a.ID, &a.HouseholdID, &a.Name, &a.Category,
		&purchasedOn, &priceCents, &warrantyMonths, &warrantyUntil,
		&serialNumber, &location, &a.Notes, &receiptDocID,
		&createdAt, &updatedAt, &createdBy,
	); err != nil {
		return domain.Asset{}, mapErr(err)
	}
	if purchasedOn.Valid {
		v := purchasedOn.String
		a.PurchasedOn = &v
	}
	if priceCents.Valid {
		v := priceCents.Int64
		a.PriceCents = &v
	}
	if warrantyMonths.Valid {
		v := int(warrantyMonths.Int64)
		a.WarrantyMonths = &v
	}
	if warrantyUntil.Valid {
		v := warrantyUntil.String
		a.WarrantyUntil = &v
	}
	if serialNumber.Valid {
		v := serialNumber.String
		a.SerialNumber = &v
	}
	if location.Valid {
		v := location.String
		a.Location = &v
	}
	if receiptDocID.Valid {
		v := receiptDocID.String
		a.ReceiptDocumentID = &v
	}
	if createdBy.Valid {
		v := createdBy.String
		a.CreatedBy = &v
	}
	a.CreatedAt = fromTS(createdAt)
	a.UpdatedAt = fromTS(updatedAt)
	return a, nil
}

// CreateAsset inserts a new asset row for a household.
func (s *Store) CreateAsset(ctx context.Context, a domain.Asset) error {
	return s.exec(ctx, s.db, `INSERT INTO asset (`+assetCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, a.HouseholdID, a.Name, a.Category,
		a.PurchasedOn, a.PriceCents, a.WarrantyMonths, a.WarrantyUntil,
		a.SerialNumber, a.Location, a.Notes, a.ReceiptDocumentID,
		ts(a.CreatedAt), ts(a.UpdatedAt), a.CreatedBy,
	)
}

// AssetByID returns an asset belonging to the given household, or ErrNotFound.
func (s *Store) AssetByID(ctx context.Context, householdID, id string) (domain.Asset, error) {
	return scanAsset(s.db.QueryRowContext(ctx, s.db.Rebind(
		`SELECT `+assetCols+` FROM asset WHERE id = ? AND household_id = ?`), id, householdID))
}

// ListAssets lists household assets matching f, ordered by name ASC, created_at ASC, id ASC.
func (s *Store) ListAssets(ctx context.Context, householdID string, f domain.AssetFilter) ([]domain.Asset, error) {
	q := `SELECT ` + assetCols + ` FROM asset WHERE household_id = ?`
	args := []any{householdID}

	if f.Category != "" {
		q += ` AND category = ?`
		args = append(args, f.Category)
	}
	if f.Q != "" {
		pattern := "%" + escapeLike(strings.ToLower(f.Q)) + "%"
		q += ` AND (LOWER(name) LIKE ? ESCAPE '\' OR LOWER(COALESCE(serial_number, '')) LIKE ? ESCAPE '\')`
		args = append(args, pattern, pattern)
	}
	if f.WarrantyExpiringFrom != "" {
		q += ` AND warranty_until IS NOT NULL AND warranty_until >= ?`
		args = append(args, f.WarrantyExpiringFrom)
	}
	if f.WarrantyExpiringTo != "" {
		q += ` AND warranty_until IS NOT NULL AND warranty_until <= ?`
		args = append(args, f.WarrantyExpiringTo)
	}

	q += ` ORDER BY name ASC, created_at ASC, id ASC`

	rows, err := s.db.QueryContext(ctx, s.db.Rebind(q), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Asset
	for rows.Next() {
		a, err := scanAsset(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// UpdateAsset updates an existing asset in the given household, or returns ErrNotFound.
func (s *Store) UpdateAsset(ctx context.Context, a domain.Asset) error {
	res, err := s.db.ExecContext(ctx, s.db.Rebind(
		`UPDATE asset SET name = ?, category = ?, purchased_on = ?, price_cents = ?,
			warranty_months = ?, warranty_until = ?, serial_number = ?, location = ?,
			notes = ?, receipt_document_id = ?, updated_at = ?
		WHERE id = ? AND household_id = ?`),
		a.Name, a.Category, a.PurchasedOn, a.PriceCents,
		a.WarrantyMonths, a.WarrantyUntil, a.SerialNumber, a.Location,
		a.Notes, a.ReceiptDocumentID, ts(a.UpdatedAt),
		a.ID, a.HouseholdID,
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

// DeleteAsset deletes an asset belonging to the given household, or returns ErrNotFound.
func (s *Store) DeleteAsset(ctx context.Context, householdID, id string) error {
	res, err := s.db.ExecContext(ctx, s.db.Rebind(`DELETE FROM asset WHERE id = ? AND household_id = ?`), id, householdID)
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
