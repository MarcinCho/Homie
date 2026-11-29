-- Dokumenty (Sejf): metadane plików gospodarstwa. Treść pliku leży zaszyfrowana DEK-iem
-- gospodarstwa pod katalogiem plików (FilesDir/documents/), w bazie wyłącznie metadane.
-- Daty to tekst RRRR-MM-DD albo NULL (walidacja kalendarzowa w domenie). Tagi trzymamy
-- jako tekst rozdzielany przecinkami, żeby wyszukiwanie było jednym LIKE na obu silnikach.
-- created_by podąża za wzorcem cook_user_id: po usunięciu konta zostaje NULL.
CREATE TABLE document (
    id TEXT PRIMARY KEY,
    household_id TEXT NOT NULL REFERENCES household(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    category TEXT NOT NULL CHECK (category IN ('identity', 'property', 'vehicle', 'insurance', 'warranty', 'health', 'contract', 'other')),
    issuer TEXT NOT NULL DEFAULT '',
    number TEXT NOT NULL DEFAULT '',
    issued_on TEXT,
    valid_from TEXT,
    valid_until TEXT,
    notes TEXT NOT NULL DEFAULT '',
    tags TEXT NOT NULL DEFAULT '',
    sensitive INTEGER NOT NULL DEFAULT 0 CHECK (sensitive IN (0, 1)),
    original_filename TEXT NOT NULL,
    content_type TEXT NOT NULL CHECK (content_type IN ('application/pdf', 'image/jpeg', 'image/png')),
    size INTEGER NOT NULL CHECK (size > 0),
    sha256 TEXT NOT NULL,
    storage_key TEXT NOT NULL UNIQUE,
    created_by TEXT REFERENCES app_user(id) ON DELETE SET NULL,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL
);

CREATE INDEX idx_document_household ON document (household_id);

CREATE INDEX idx_document_household_valid_until ON document (household_id, valid_until)