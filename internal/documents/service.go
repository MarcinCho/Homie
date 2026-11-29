// Package documents obsługuje sejf dokumentów gospodarstwa: walidację metadanych,
// przetwarzanie plików (węch typu po treści, usuwanie metadanych EXIF) i szyfrowaną
// trwałość. Pakiet nie zna HTTP: handler przekazuje czyste dane (bajty pliku i pola
// formularza), a serwis zwraca struktury domenowe i błędy do zmapowania w errors.go.
package documents

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"mealplan/internal/auth"
	"mealplan/internal/domain"
	"mealplan/internal/store"
)

const (
	maxTitle    = 200
	maxIssuer   = 200
	maxNumber   = 100
	maxNotes    = 2000
	maxTags     = 10
	maxTagLen   = 40
	maxFilename = 255
	sniffLen    = 512 // tyle bajtów czyta http.DetectContentType
	jpegQuality = 85  // jakość ponownego zapisu JPEG (usuwa EXIF/GPS)
	// MaxFileSize ogranicza rozmiar pliku po przetworzeniu; handler dodatkowo ogranicza
	// całe ciało żądania http.MaxBytesReaderem (multipart ma narzut na nagłówki części).
	MaxFileSize = 25 << 20
	// maxPixels ogranicza dekompresję obrazów: małe archiwum mogłoby rozpakować się
	// do gigabajtów pamięci (bomba dekompresji). ~32 Mpix pokrywa skany i zdjęcia z telefonu.
	maxPixels = 32 << 20
)

// Categories to dozwolone kategorie dokumentów (enum w schemacie bazy i OpenAPI).
var Categories = []string{"identity", "property", "vehicle", "insurance", "warranty", "health", "contract", "other"}

// ValidCategory raportuje, czy tekst jest znaną kategorią.
func ValidCategory(c string) bool {
	for _, v := range Categories {
		if c == v {
			return true
		}
	}
	return false
}

var (
	// ErrUnsupported oznacza plik innego typu niż PDF/JPEG/PNG albo obrazu, którego
	// nie da się zdekodować (handler mapuje go na 415 unsupported_type).
	ErrUnsupported = errors.New("documents: file type is not supported")
	// ErrTooLarge oznacza plik powyżej limitu (handler mapuje go na 413 too_large).
	ErrTooLarge = errors.New("documents: file is too large")
	// ErrQuota oznacza przekroczenie limitu miejsca gospodarstwa (handler mapuje na 413 quota_exceeded).
	ErrQuota = errors.New("documents: storage quota exceeded")
)

// QuotaError niesie obecne użycie i limit gospodarstwa przy odmowie uploadu.
type QuotaError struct {
	UsedBytes  int64
	QuotaBytes int64
}

func (e *QuotaError) Error() string { return ErrQuota.Error() }
func (e *QuotaError) Unwrap() error { return ErrQuota }

// Viewer opisuje, kto woła serwis: gospodarstwo i rola z sesji. Domena nie zna
// auth.Principal — handler tłumaczy principal na widza.
type Viewer struct {
	HouseholdID string
	UserID      string
	Admin       bool
}

// Repo to trwałość dokumentów plus szyfrowanie gospodarstwa (DEK nie wychodzi poza store).
type Repo interface {
	CreateDocument(ctx context.Context, d domain.Document) error
	UpdateDocument(ctx context.Context, d domain.Document) error
	DocumentByID(ctx context.Context, householdID, id string) (domain.Document, error)
	ListDocuments(ctx context.Context, householdID string, f domain.DocumentFilter, includeSensitive bool) ([]domain.Document, error)
	DeleteDocument(ctx context.Context, householdID, id string) (string, error)
	HouseholdFilesBytes(ctx context.Context, householdID string) (int64, error)
	SealHousehold(ctx context.Context, householdID string, data []byte) ([]byte, error)
	OpenHousehold(ctx context.Context, householdID string, sealed []byte) ([]byte, error)
}

// Auditor zapisuje zdarzenia audytu; opcjonalny (nil w testach). Implementuje store.Store.
type Auditor interface {
	InsertAudit(ctx context.Context, e domain.AuditEvent) error
}

// ListFilter to filtry listy widziane przez serwis. ExpiringWithinDays to nil albo
// liczba dni (0 = kończą się dziś); okno dat liczone jest od zegara serwisu.
type ListFilter struct {
	Q                  string
	Category           string
	ExpiringWithinDays *int
}

// UploadInput to metadane formularza plus surowa treść pliku. Filename służy wyłącznie
// do wyświetlenia (nigdy nie staje się ścieżką na dysku).
type UploadInput struct {
	Title, Category string
	Issuer, Number  string
	IssuedOn        string
	ValidFrom       string
	ValidUntil      string
	Notes           string
	Tags            []string
	Sensitive       bool
	Filename        string
	Content         []byte
}

// UpdateInput to zmiany metadanych; pola wskaźnikowe nil znaczy „bez zmian", a daty
// „" czyszczą wartość. Sensitive zmienia wyłącznie administrator (inaczej ErrForbidden).
type UpdateInput struct {
	Title      *string
	Category   *string
	Issuer     *string
	Number     *string
	IssuedOn   *string
	ValidFrom  *string
	ValidUntil *string
	Notes      *string
	Tags       []string // nil = bez zmian; pusty wycinek czyści tagi
	Sensitive  *bool
}

// Service realizuje przypadki użycia dokumentów. Działa na zaszyfrowanych plikach:
// treść pojawia się w pamięci tylko na czas przetworzenia i wysłania.
type Service struct {
	repo       Repo
	files      *Files
	audit      Auditor
	now        func() time.Time
	quotaBytes int64
}

func New(repo Repo, files *Files, audit Auditor, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{repo: repo, files: files, audit: audit, now: now}
}

// SetQuota ustawia limit bajtów dokumentów na gospodarstwo (0 lub ujemny = bez limitu).
func (s *Service) SetQuota(bytes int64) {
	if bytes < 0 {
		bytes = 0
	}
	s.quotaBytes = bytes
}

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{domain.ErrInvalid}, a...)...)
}

// Upload waliduje metadane, przetwarza plik (węch typu, EXIF strip dla obrazów),
// szyfruje, zapisuje na dysk i dopiero potem dodaje wiersz metadanych. Przy porażce
// zapisu do bazy plik jest usuwany (best effort) — nie zostaje sierota na dysku.
func (s *Service) Upload(ctx context.Context, v Viewer, in UploadInput) (domain.Document, error) {
	if in.Sensitive && !v.Admin {
		return domain.Document{}, auth.ErrForbidden // oznaczanie jako wrażliwe to rola administratora
	}
	m, err := buildMeta(meta{
		title: in.Title, category: in.Category, issuer: in.Issuer, number: in.Number,
		issuedOn: in.IssuedOn, validFrom: in.ValidFrom, validUntil: in.ValidUntil,
		notes: in.Notes, tags: in.Tags, filename: in.Filename,
	})
	if err != nil {
		return domain.Document{}, err
	}
	if len(in.Content) == 0 {
		return domain.Document{}, invalid("file is required")
	}
	if len(in.Content) > MaxFileSize {
		return domain.Document{}, ErrTooLarge
	}
	processed, contentType, err := processFile(in.Content)
	if err != nil {
		return domain.Document{}, err
	}
	if s.quotaBytes > 0 {
		used, err := s.repo.HouseholdFilesBytes(ctx, v.HouseholdID)
		if err != nil {
			return domain.Document{}, err
		}
		if used+int64(len(processed)) > s.quotaBytes {
			s.auditDetails(ctx, v, domain.AuditQuotaExceeded, fmt.Sprintf("used=%d new=%d quota=%d", used, len(processed), s.quotaBytes))
			return domain.Document{}, &QuotaError{UsedBytes: used, QuotaBytes: s.quotaBytes}
		}
	}
	key, err := newStorageKey()
	if err != nil {
		return domain.Document{}, err
	}
	sealed, err := s.repo.SealHousehold(ctx, v.HouseholdID, processed)
	if err != nil {
		return domain.Document{}, err
	}
	if err := s.files.Save(key, sealed); err != nil {
		return domain.Document{}, err
	}
	now := s.now().UTC()
	d := domain.Document{
		ID: auth.NewID(), HouseholdID: v.HouseholdID,
		Title: m.title, Category: m.category, Issuer: m.issuer, Number: m.number,
		IssuedOn: m.issuedOn, ValidFrom: m.validFrom, ValidUntil: m.validUntil,
		Notes: m.notes, Tags: m.tags, Sensitive: in.Sensitive,
		OriginalFilename: m.filename, ContentType: contentType,
		Size: int64(len(processed)), SHA256: sha256Hex(processed), StorageKey: key,
		CreatedBy: v.UserID, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.repo.CreateDocument(ctx, d); err != nil {
		_ = s.files.Delete(key) // best effort: wiersza nie ma, plik nie może zostać sierotą
		return domain.Document{}, err
	}
	return d, nil
}

// Usage zwraca obecne użycie miejsca w Sejfie oraz skonfigurowany limit (nil gdy brak limitu).
func (s *Service) Usage(ctx context.Context, v Viewer) (filesBytes int64, quotaBytes *int64, err error) {
	used, err := s.repo.HouseholdFilesBytes(ctx, v.HouseholdID)
	if err != nil {
		return 0, nil, err
	}
	if s.quotaBytes > 0 {
		q := s.quotaBytes
		quotaBytes = &q
	}
	return used, quotaBytes, nil
}

// List zwraca dokumenty widoczne dla wołającego (członek nie dostaje wrażliwych).
// Lista nie zapisuje zdarzeń audytu — to tylko spis, nie dostęp do treści.
func (s *Service) List(ctx context.Context, v Viewer, f ListFilter) ([]domain.Document, error) {
	sf := domain.DocumentFilter{Q: strings.TrimSpace(f.Q), Category: f.Category}
	if sf.Category != "" && !ValidCategory(sf.Category) {
		return nil, invalid("unknown category")
	}
	if days := f.ExpiringWithinDays; days != nil {
		if *days < 0 || *days > 365 {
			return nil, invalid("expiringWithin must be 0 to 365")
		}
		today := s.now()
		sf.ValidUntilFrom = today.Format(dateLayout)
		sf.ValidUntilTo = today.AddDate(0, 0, *days).Format(dateLayout)
	}
	return s.repo.ListDocuments(ctx, v.HouseholdID, sf, v.Admin)
}

// Get zwraca metadane dokumentu i zapisuje zdarzenie document_opened (audyt dostępu).
func (s *Service) Get(ctx context.Context, v Viewer, id string) (domain.Document, error) {
	d, err := s.visible(ctx, v, id)
	if err != nil {
		return domain.Document{}, err
	}
	s.auditEvent(ctx, v, domain.AuditDocumentOpened, d.ID)
	return d, nil
}

// Open zwraca metadane i odszyfrowaną treść pliku (download) i zapisuje zdarzenie
// document_downloaded. Odszyfrowanie obcym DEK-iem albo uszkodzony plik dają błąd.
func (s *Service) Open(ctx context.Context, v Viewer, id string) (domain.Document, []byte, error) {
	d, err := s.visible(ctx, v, id)
	if err != nil {
		return domain.Document{}, nil, err
	}
	sealed, err := s.files.Read(d.StorageKey)
	if err != nil {
		return domain.Document{}, nil, err
	}
	plain, err := s.repo.OpenHousehold(ctx, v.HouseholdID, sealed)
	if err != nil {
		return domain.Document{}, nil, err
	}
	s.auditEvent(ctx, v, domain.AuditDocumentDownloaded, d.ID)
	return d, plain, nil
}

// Update podmienia metadane. Najpierw widoczność: dokument wrażliwy jest dla członka
// niewidoczny (404) także wtedy, gdy próbuje zmienić sensitive — sygnał 403 nie zdradza
// więc istnienia dokumentu. Sensitive zmienia wyłącznie administrator (ErrForbidden).
func (s *Service) Update(ctx context.Context, v Viewer, id string, in UpdateInput) (domain.Document, error) {
	d, err := s.visible(ctx, v, id)
	if err != nil {
		return domain.Document{}, err
	}
	if in.Sensitive != nil && !v.Admin {
		return domain.Document{}, auth.ErrForbidden
	}
	if in.Title != nil {
		d.Title = *in.Title
	}
	if in.Category != nil {
		d.Category = *in.Category
	}
	if in.Issuer != nil {
		d.Issuer = *in.Issuer
	}
	if in.Number != nil {
		d.Number = *in.Number
	}
	if in.IssuedOn != nil {
		d.IssuedOn = *in.IssuedOn
	}
	if in.ValidFrom != nil {
		d.ValidFrom = *in.ValidFrom
	}
	if in.ValidUntil != nil {
		d.ValidUntil = *in.ValidUntil
	}
	if in.Notes != nil {
		d.Notes = *in.Notes
	}
	if in.Tags != nil {
		d.Tags = in.Tags
	}
	if in.Sensitive != nil {
		d.Sensitive = *in.Sensitive
	}
	m, err := buildMeta(meta{
		title: d.Title, category: d.Category, issuer: d.Issuer, number: d.Number,
		issuedOn: d.IssuedOn, validFrom: d.ValidFrom, validUntil: d.ValidUntil,
		notes: d.Notes, tags: d.Tags, filename: d.OriginalFilename,
	})
	if err != nil {
		return domain.Document{}, err
	}
	d.Title, d.Category, d.Issuer, d.Number = m.title, m.category, m.issuer, m.number
	d.IssuedOn, d.ValidFrom, d.ValidUntil, d.Notes = m.issuedOn, m.validFrom, m.validUntil, m.notes
	d.Tags = m.tags
	d.UpdatedAt = s.now().UTC()
	if err := s.repo.UpdateDocument(ctx, d); err != nil {
		return domain.Document{}, err
	}
	return d, nil
}

// Delete usuwa wiersz, a potem plik (best effort). Dokument wrażliwy usunie tylko administrator,
// bo dla członka jest niewidoczny.
func (s *Service) Delete(ctx context.Context, v Viewer, id string) error {
	d, err := s.visible(ctx, v, id)
	if err != nil {
		return err
	}
	if _, err := s.repo.DeleteDocument(ctx, v.HouseholdID, id); err != nil {
		return err
	}
	_ = s.files.Delete(d.StorageKey) // best effort: wiersz już nie istnieje
	return nil
}

// visible zwraca dokument, gdy wołający może go zobaczyć: wrażliwy widzi wyłącznie
// administrator. Dla członka dokument wrażliwy to ten sam wynik co obcy zasób (404).
func (s *Service) visible(ctx context.Context, v Viewer, id string) (domain.Document, error) {
	d, err := s.repo.DocumentByID(ctx, v.HouseholdID, id)
	if err != nil {
		return domain.Document{}, err
	}
	if d.Sensitive && !v.Admin {
		return domain.Document{}, store.ErrNotFound
	}
	return d, nil
}

// auditEvent zapisuje zdarzenie audytu (best effort: porażka nie blokuje dostępu).
// Szczegóły to identyfikator dokumentu — metadane są jawnym tekstem w bazie, więc nie
// ujawniają niczego, czego audit nie widziałby w tabeli document.
func (s *Service) auditEvent(ctx context.Context, v Viewer, typ, documentID string) {
	s.auditDetails(ctx, v, typ, "document="+documentID)
}

func (s *Service) auditDetails(ctx context.Context, v Viewer, typ, details string) {
	if s.audit == nil {
		return
	}
	_ = s.audit.InsertAudit(ctx, domain.AuditEvent{
		ID: auth.NewID(), HouseholdID: v.HouseholdID, UserID: v.UserID,
		Type: typ, Details: details, At: s.now(),
	})
}

const dateLayout = "2006-01-02"

type meta struct {
	title, category, issuer, number        string
	issuedOn, validFrom, validUntil, notes string
	tags                                   []string
	filename                               string
}

// buildMeta czyści i sprawdza pola metadanych: długości, znaki sterujące, enum kategorii,
// daty kalendarzowe (RRRR-MM-DD) i spójność okresu ważności, tagi i nazwę pliku.
func buildMeta(in meta) (meta, error) {
	// Pola tekstowe: obcięcie marginesów i kontrola znaków sterujących (Postgres nie
	// przechowuje NUL, a sterujące nie mają miejsca w tekście widocznym dla użytkownika).
	for _, f := range []*string{&in.title, &in.category, &in.issuer, &in.number, &in.issuedOn, &in.validFrom, &in.validUntil, &in.notes, &in.filename} {
		*f = strings.TrimSpace(*f)
		if domain.HasControl(*f) {
			return meta{}, invalid("text must not contain control characters")
		}
	}
	if n := utf8.RuneCountInString(in.title); n == 0 || n > maxTitle {
		return meta{}, invalid("title must be 1 to %d characters", maxTitle)
	}
	if !ValidCategory(in.category) {
		return meta{}, invalid("category must be one of: %s", strings.Join(Categories, ", "))
	}
	if n := utf8.RuneCountInString(in.issuer); n > maxIssuer {
		return meta{}, invalid("issuer must be at most %d characters", maxIssuer)
	}
	if n := utf8.RuneCountInString(in.number); n > maxNumber {
		return meta{}, invalid("number must be at most %d characters", maxNumber)
	}
	if n := utf8.RuneCountInString(in.notes); n > maxNotes {
		return meta{}, invalid("notes must be at most %d characters", maxNotes)
	}
	for name, v := range map[string]string{"issuedOn": in.issuedOn, "validFrom": in.validFrom, "validUntil": in.validUntil} {
		if v == "" {
			continue
		}
		// time.Parse wymaga pełnego formatu i odrzuca nieistniejące daty (np. 30 lutego).
		if _, err := time.Parse(dateLayout, v); err != nil {
			return meta{}, invalid("%s must be a date in YYYY-MM-DD format", name)
		}
	}
	// Daty mają ustalony format RRRR-MM-DD, więc porównanie tekstowe jest chronologiczne.
	if in.validFrom != "" && in.validUntil != "" && in.validUntil < in.validFrom {
		return meta{}, invalid("validUntil must not be earlier than validFrom")
	}
	if len(in.tags) > maxTags {
		return meta{}, invalid("at most %d tags", maxTags)
	}
	seen := map[string]bool{}
	clean := []string{}
	for _, tag := range in.tags {
		tag = strings.TrimSpace(tag)
		if domain.HasControl(tag) {
			return meta{}, invalid("text must not contain control characters")
		}
		if tag == "" {
			continue
		}
		if n := utf8.RuneCountInString(tag); n > maxTagLen {
			return meta{}, invalid("each tag must be at most %d characters", maxTagLen)
		}
		if !seen[tag] {
			seen[tag] = true
			clean = append(clean, tag)
		}
	}
	in.tags = clean
	if n := utf8.RuneCountInString(in.filename); n == 0 || n > maxFilename {
		return meta{}, invalid("filename must be 1 to %d characters", maxFilename)
	}
	return in, nil
}
