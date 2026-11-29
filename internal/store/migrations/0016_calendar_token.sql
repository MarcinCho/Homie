-- Token prywatnego kanału iCal (Etap 5b): najwyżej jeden aktywny token na gospodarstwo.
-- W bazie trafia wyłącznie hash SHA-256 (hex), a pełny token zwracany jest jednorazowo przy rotacji.
CREATE TABLE calendar_token (
    household_id TEXT PRIMARY KEY REFERENCES household(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    created_at BIGINT NOT NULL
)
