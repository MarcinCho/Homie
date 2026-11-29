-- Klucze gospodarstw (envelope: DEK zawinięty KEK-iem z sejfu). W bazie leży wyłącznie
-- zawinięty klucz — sam DEK istnieje tylko w pamięci procesu. Wiersz powstaje leniwie,
-- przy pierwszym szyfrowaniu sekretu lub pliku gospodarstwa. wrapped_dek trzyma base64
-- (nonce || szyfrogram AES-256-GCM), żeby migracja była identyczna dla SQLite i Postgresa.
CREATE TABLE household_key (
    household_id TEXT PRIMARY KEY REFERENCES household(id) ON DELETE CASCADE,
    wrapped_dek TEXT NOT NULL,
    version BIGINT NOT NULL,
    created_at BIGINT NOT NULL
)
