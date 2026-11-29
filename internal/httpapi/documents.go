// Handlery modułu Dokumenty (Sejf): multipart upload z limitem ciała żądania, lista
// z filtrami, szczegóły i download (audyt dostępu), zmiana metadanych i usuwanie.
// Warstwa zna HTTP, ale nie zna SQL: całą logikę i trwałość robi internal/documents.
package httpapi

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"mealplan/internal/documents"
	"mealplan/internal/domain"
)

// documentJSON to metadane dokumentu w odpowiedziach API. Daty opcjonalne są null,
// gdy nie ustawiono ich w dokumencie.
type documentJSON struct {
	ID               string    `json:"id"`
	Title            string    `json:"title"`
	Category         string    `json:"category"`
	Issuer           string    `json:"issuer"`
	Number           string    `json:"number"`
	IssuedOn         *string   `json:"issuedOn"`
	ValidFrom        *string   `json:"validFrom"`
	ValidUntil       *string   `json:"validUntil"`
	Notes            string    `json:"notes"`
	Tags             []string  `json:"tags"`
	Sensitive        bool      `json:"sensitive"`
	OriginalFilename string    `json:"originalFilename"`
	ContentType      string    `json:"contentType"`
	Size             int64     `json:"size"`
	SHA256           string    `json:"sha256"`
	CreatedBy        *string   `json:"createdBy"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

func toDocumentJSON(d domain.Document) documentJSON {
	return documentJSON{
		ID: d.ID, Title: d.Title, Category: d.Category, Issuer: d.Issuer, Number: d.Number,
		IssuedOn: nullable(d.IssuedOn), ValidFrom: nullable(d.ValidFrom), ValidUntil: nullable(d.ValidUntil),
		Notes: d.Notes, Tags: orEmpty(d.Tags), Sensitive: d.Sensitive,
		OriginalFilename: d.OriginalFilename, ContentType: d.ContentType,
		Size: d.Size, SHA256: d.SHA256, CreatedBy: nullable(d.CreatedBy),
		CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
	}
}

// viewerFrom tłumaczy principal sesji na widza domeny dokumentów.
func viewerFrom(r *http.Request) documents.Viewer {
	p := principalFrom(r)
	return documents.Viewer{HouseholdID: p.HouseholdID, UserID: p.UserID, Admin: p.Role == domain.RoleAdmin}
}

func (s *Server) handleHouseholdUsage(w http.ResponseWriter, r *http.Request) {
	filesBytes, quotaBytes, err := s.deps.Documents.Usage(r.Context(), viewerFrom(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		FilesBytes int64  `json:"filesBytes"`
		QuotaBytes *int64 `json:"quotaBytes"`
	}{
		FilesBytes: filesBytes,
		QuotaBytes: quotaBytes,
	})
}

func (s *Server) handleListDocuments(w http.ResponseWriter, r *http.Request) {
	f := documents.ListFilter{Q: r.URL.Query().Get("q"), Category: r.URL.Query().Get("category")}
	if raw := r.URL.Query().Get("expiring_within"); raw != "" {
		days, err := strconv.Atoi(raw)
		if err != nil {
			s.fail(w, r, fmt.Errorf("%w: expiringWithin must be a number of days", domain.ErrInvalid))
			return
		}
		f.ExpiringWithinDays = &days
	}
	list, err := s.deps.Documents.List(r.Context(), viewerFrom(r), f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]documentJSON, 0, len(list))
	for _, d := range list {
		out = append(out, toDocumentJSON(d))
	}
	writeJSON(w, http.StatusOK, out)
}

// handleUploadDocument przyjmuje multipart/form-data: pole file plus pola metadanych
// jako form values. Limit 25 MB pilnuje http.MaxBytesReader na całym ciele żądania.
func (s *Server) handleUploadDocument(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, documents.MaxFileSize+(1<<20))
	if err := r.ParseMultipartForm(8 << 20); err != nil { // większe pliki lądują w plikach tymczasowych
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large", "uploaded file is too large")
			return
		}
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type must be multipart/form-data")
		return
	}
	defer func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll() // sprząta pliki tymczasowe nadmiaru multipart
		}
	}()
	file, header, err := r.FormFile("file")
	if err != nil {
		s.fail(w, r, fmt.Errorf("%w: file is required", domain.ErrInvalid))
		return
	}
	defer file.Close()
	content, err := io.ReadAll(file)
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large", "uploaded file is too large")
			return
		}
		s.fail(w, r, err)
		return
	}
	// Tagi: pole tags z przecinkami albo kilka pól tags naraz.
	var tags []string
	for _, raw := range r.MultipartForm.Value["tags"] {
		tags = append(tags, strings.Split(raw, ",")...)
	}
	doc, err := s.deps.Documents.Upload(r.Context(), viewerFrom(r), documents.UploadInput{
		Title: formValue(r.MultipartForm.Value, "title"), Category: formValue(r.MultipartForm.Value, "category"),
		Issuer: formValue(r.MultipartForm.Value, "issuer"), Number: formValue(r.MultipartForm.Value, "number"),
		IssuedOn: formValue(r.MultipartForm.Value, "issuedOn"), ValidFrom: formValue(r.MultipartForm.Value, "validFrom"), ValidUntil: formValue(r.MultipartForm.Value, "validUntil"),
		Notes: formValue(r.MultipartForm.Value, "notes"), Tags: tags, Sensitive: formValue(r.MultipartForm.Value, "sensitive") == "true",
		Filename: header.Filename, Content: content,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toDocumentJSON(doc))
}

func (s *Server) handleGetDocument(w http.ResponseWriter, r *http.Request) {
	d, err := s.deps.Documents.Get(r.Context(), viewerFrom(r), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toDocumentJSON(d))
}

// handleDownloadDocument wysyła odszyfrowany plik: zawsze jako załącznik (PDF nie otwiera
// się w przeglądarce, a nazwa pliku jest kodowana bezpiecznie), bez cache.
func (s *Server) handleDownloadDocument(w http.ResponseWriter, r *http.Request) {
	d, data, err := s.deps.Documents.Open(r.Context(), viewerFrom(r), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", d.ContentType)
	// mime.FormatMediaType koduje nazwę RFC 2231 (filename*=UTF-8''...) albo cytuje ją,
	// więc znaki specjalne i tekst spoza ASCII nie mogą podmienić nagłówka.
	if cd := mime.FormatMediaType("attachment", map[string]string{"filename": d.OriginalFilename}); cd != "" {
		w.Header().Set("Content-Disposition", cd)
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// handlePatchDocument zmienia metadane. Zmiana sensitive przez członka to 403 (pilnuje
// domena); dokument wrażliwy jest dla członka niewidoczny, więc dostaje 404.
func (s *Server) handlePatchDocument(w http.ResponseWriter, r *http.Request) {
	var in documentPatchJSON
	if !decode(w, r, &in) {
		return
	}
	doc, err := s.deps.Documents.Update(r.Context(), viewerFrom(r), r.PathValue("id"), in.toInput())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toDocumentJSON(doc))
}

func (s *Server) handleDeleteDocument(w http.ResponseWriter, r *http.Request) {
	if err := s.deps.Documents.Delete(r.Context(), viewerFrom(r), r.PathValue("id")); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// documentPatchJSON odpowiada UpdateInput: nil = pole bez zmian, daty "" czyszczą wartość.
type documentPatchJSON struct {
	Title      *string  `json:"title"`
	Category   *string  `json:"category"`
	Issuer     *string  `json:"issuer"`
	Number     *string  `json:"number"`
	IssuedOn   *string  `json:"issuedOn"`
	ValidFrom  *string  `json:"validFrom"`
	ValidUntil *string  `json:"validUntil"`
	Notes      *string  `json:"notes"`
	Tags       []string `json:"tags"`
	Sensitive  *bool    `json:"sensitive"`
}

func (in documentPatchJSON) toInput() documents.UpdateInput {
	return documents.UpdateInput{
		Title: in.Title, Category: in.Category, Issuer: in.Issuer, Number: in.Number,
		IssuedOn: in.IssuedOn, ValidFrom: in.ValidFrom, ValidUntil: in.ValidUntil,
		Notes: in.Notes, Tags: in.Tags, Sensitive: in.Sensitive,
	}
}

func formValue(form map[string][]string, name string) string {
	if v := form[name]; len(v) > 0 {
		return v[0]
	}
	return ""
}
