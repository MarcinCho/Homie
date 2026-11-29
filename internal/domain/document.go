package domain

import "time"

// Document to wpis metadanych jednego pliku w sejfie gospodarstwa. Treść pliku nigdy
// nie jest częścią tej struktury: leży zaszyfrowana pod StorageKey w katalogu plików.
type Document struct {
	ID, HouseholdID string
	Title           string
	Category        string // jedna z wartości documents.Categories
	Issuer          string
	Number          string
	IssuedOn        string // "" albo RRRR-MM-DD
	ValidFrom       string // "" albo RRRR-MM-DD
	ValidUntil      string // "" albo RRRR-MM-DD
	Notes           string
	Tags            []string
	Sensitive       bool // true = widoczny wyłącznie dla administratora gospodarstwa
	// Plik: oryginalna nazwa służy tylko do wyświetlenia (nigdy nie trafia na dysk),
	// ContentType jest wynikiem węchu treści, Size i SHA256 dotyczą pliku po przetworzeniu.
	OriginalFilename string
	ContentType      string
	Size             int64
	SHA256           string
	StorageKey       string // względna ścieżka pod katalogiem plików, generowana przez serwer
	CreatedBy        string // "" gdy konto autora zostało usunięte (ON DELETE SET NULL)
	CreatedAt        time.Time
	UpdatedAt        time.Time
}
