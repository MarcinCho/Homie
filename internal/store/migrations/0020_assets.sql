-- Sprzęty (inwentarz domu, gwarancje).
-- Izolacja gospodarstw przez household_id, a opcjonalny link do paragonu w tabeli document
-- czyści się automatycznie po usunięciu dokumentu (ON DELETE SET NULL).
CREATE TABLE asset (
    id TEXT PRIMARY KEY,
    household_id TEXT NOT NULL REFERENCES household(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    category TEXT NOT NULL DEFAULT 'other' CHECK (category IN ('electronics', 'appliance', 'furniture', 'garden', 'vehicle', 'hobby', 'other')),
    purchased_on TEXT,
    price_cents INTEGER CHECK (price_cents IS NULL OR (price_cents >= 1 AND price_cents <= 100000000)),
    warranty_months INTEGER CHECK (warranty_months IS NULL OR (warranty_months >= 1 AND warranty_months <= 240)),
    warranty_until TEXT,
    serial_number TEXT,
    location TEXT,
    notes TEXT NOT NULL DEFAULT '',
    receipt_document_id TEXT REFERENCES document(id) ON DELETE SET NULL,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL,
    created_by TEXT
);

CREATE INDEX idx_asset_household ON asset (household_id);

CREATE INDEX idx_asset_household_warranty_until ON asset (household_id, warranty_until);
