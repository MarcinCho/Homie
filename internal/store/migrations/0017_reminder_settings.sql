-- Ustawienia dziennych przypomnień PWA per użytkownik (wiersz tworzony leniwie przy pierwszym zapisie).
CREATE TABLE reminder_settings (
    user_id TEXT PRIMARY KEY REFERENCES app_user(id) ON DELETE CASCADE,
    enabled INTEGER NOT NULL DEFAULT 0,
    hour INTEGER NOT NULL DEFAULT 8 CHECK (hour >= 0 AND hour <= 23),
    updated_at BIGINT NOT NULL
)
