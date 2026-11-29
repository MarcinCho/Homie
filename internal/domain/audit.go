package domain

// Typy zdarzeń audytu (kolumna type w audit_event). Starsze zdarzenia konta — setup,
// login, login_failed, invite_created, invite_revoked, invite_accepted, role_changed,
// member_removed — używają nadal literałów w internal/auth; nowe zdarzenia korzystają
// z tych stałych. Zdarzenia serwerowe (backup, rotacja kluczy) mają puste HouseholdID
// i UserID: kolumny audit_event od początku dopuszczają NULL.
const (
	AuditSecretChanged        = "secret_changed"         // ustawienie albo usunięcie klucza OpenRouter (details: action=set|removed)
	AuditKeyRotated           = "key_rotated"            // rewrap DEK-ów pod nowym KEK-iem (details: keys=N)
	AuditBackupCreated        = "backup_created"         // udana kopia zapasowa z CLI (details: bytes=N)
	AuditBackupFailed         = "backup_failed"          // nieudana próba kopii (details: err=...)
	AuditDocumentOpened       = "document_opened"        // zarezerwowane dla Etapu 2 (Dokumenty)
	AuditDocumentDownloaded   = "document_downloaded"    // zarezerwowane dla Etapu 2 (Dokumenty)
	AuditCalendarTokenRotated = "calendar_token_rotated" // wygenerowanie lub rotacja tokenu kanału iCal
	AuditCalendarTokenRevoked = "calendar_token_revoked" // cofnięcie tokenu kanału iCal
)
