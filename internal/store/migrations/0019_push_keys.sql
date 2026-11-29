-- Singleton pary kluczy VAPID (P-256) serwera do uwierzytelniania wysyłki Web Push (RFC 8292).
CREATE TABLE push_keys (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    public_key TEXT NOT NULL,
    private_key TEXT NOT NULL,
    created_at BIGINT NOT NULL
)
