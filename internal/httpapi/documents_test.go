package httpapi_test

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mealplan/internal/documents"
)

// pdfContent to minimalny „plik PDF", który węch rozpozna (PDF zostaje bez zmian).
func pdfContent(marker string) []byte {
	return []byte("%PDF-1.4\n%" + marker + "\n")
}

// doMultipart wysyła żądanie multipart/form-data z polami i plikiem, z nagłówkiem CSRF.
func (c *client) doMultipart(path string, fields map[string]string, filename string, content []byte) *httptest.ResponseRecorder {
	c.t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	fw, _ := w.CreateFormFile("file", filename)
	_, _ = fw.Write(content)
	_ = w.Close()
	req := httptest.NewRequest("POST", path, &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	for k, v := range c.cookies {
		req.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	if c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	return rec
}

// memberClient wystawia zaproszenie z konta administratora i loguje członka.
func (e *env) memberClient(t *testing.T, admin *client, login string) *client {
	t.Helper()
	rec := admin.do("POST", "/api/v1/auth/invites", map[string]string{"role": "member"})
	var invited struct{ Token string }
	decode(t, rec, &invited)
	c := e.client(t)
	if rec := c.do("POST", "/api/v1/auth/invitations/"+invited.Token+"/accept", map[string]string{
		"login": login, "password": "another-long-password", "displayName": "Członek",
	}); rec.Code != 204 {
		t.Fatalf("accept: %d %s", rec.Code, rec.Body)
	}
	c.useCSRF()
	return c
}

// uploadDoc wgrywa dokument i zwraca rekorder (do asercji statusu).
func uploadDoc(t *testing.T, c *client, fields map[string]string, filename string, content []byte) *httptest.ResponseRecorder {
	t.Helper()
	return c.doMultipart("/api/v1/documents", fields, filename, content)
}

type documentOut struct {
	ID, Title, Category, ContentType, OriginalFilename, SHA256 string
	Tags                                                       []string
	Issuer, Number, Notes                                      string
	IssuedOn, ValidFrom, ValidUntil, CreatedBy                 *string
	Sensitive                                                  bool
	Size                                                       int64
}

func TestDocumentUploadAndDownload(t *testing.T) {
	e := newEnv(t)
	c := e.client(t)
	setup(t, c)

	rec := uploadDoc(t, c, map[string]string{
		"title": " Umowa najmu ", "category": "contract", "issuer": "Zarządca",
		"validFrom": "2026-01-01", "validUntil": "2027-01-01", "tags": "mieszkanie,najem",
	}, "umowa.pdf", pdfContent("tresc-umowy"))
	if rec.Code != 201 {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body)
	}
	var doc documentOut
	decode(t, rec, &doc)
	if doc.Title != "Umowa najmu" || doc.Category != "contract" || doc.ContentType != "application/pdf" ||
		doc.OriginalFilename != "umowa.pdf" || len(doc.Tags) != 2 || doc.Sensitive ||
		doc.ValidUntil == nil || *doc.ValidUntil != "2027-01-01" || doc.CreatedBy == nil || doc.Size == 0 {
		t.Fatalf("created: %+v", doc)
	}
	// Plik ląduje pod FilesDir/documents/ (losowa nazwa, nie nazwa oryginalna).
	matches, err := filepath.Glob(filepath.Join(e.filesDir, "documents", "*.bin"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("files on disk: %v %v", matches, err)
	}
	raw, _ := os.ReadFile(matches[0])
	if bytes.Contains(raw, []byte("tresc-umowy")) {
		t.Fatal("uploaded file must be stored encrypted")
	}

	// Download: treść odszyfrowana, nagłówki załącznika i brak cache.
	rec = c.do("GET", "/api/v1/documents/"+doc.ID+"/file", nil)
	if rec.Code != 200 {
		t.Fatalf("download: %d %s", rec.Code, rec.Body)
	}
	if got := rec.Body.Bytes(); !bytes.Equal(got, pdfContent("tresc-umowy")) {
		t.Fatalf("downloaded content mismatch: %q", got)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/pdf" {
		t.Fatalf("content type: %s", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment") || !strings.Contains(cd, "umowa.pdf") {
		t.Fatalf("content disposition: %s", cd)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("cache control: %s", cc)
	}
	if sniff := rec.Header().Get("X-Content-Type-Options"); sniff != "nosniff" {
		t.Fatalf("nosniff: %s", sniff)
	}

	// Audyt: szczegóły → document_opened, download → document_downloaded.
	if rec := c.do("GET", "/api/v1/documents/"+doc.ID, nil); rec.Code != 200 {
		t.Fatalf("details: %d %s", rec.Code, rec.Body)
	}
	var opened, downloaded int
	if err := e.st.DB().QueryRow(`SELECT COUNT(*) FROM audit_event WHERE type = 'document_opened'`).Scan(&opened); err != nil || opened != 1 {
		t.Fatalf("document_opened events: %d %v", opened, err)
	}
	if err := e.st.DB().QueryRow(`SELECT COUNT(*) FROM audit_event WHERE type = 'document_downloaded'`).Scan(&downloaded); err != nil || downloaded != 1 {
		t.Fatalf("document_downloaded events: %d %v", downloaded, err)
	}
	var hid, uid string
	if err := e.st.DB().QueryRow(`SELECT household_id, user_id FROM audit_event WHERE type = 'document_downloaded'`).Scan(&hid, &uid); err != nil || hid == "" || uid == "" {
		t.Fatalf("audit ownership: %s %s %v", hid, uid, err)
	}
}

func TestDocumentDetailsAuditsOncePerCall(t *testing.T) {
	e := newEnv(t)
	c := e.client(t)
	setup(t, c)
	rec := uploadDoc(t, c, map[string]string{"title": "Paszport", "category": "identity"}, "skan.pdf", pdfContent("x"))
	var doc struct{ ID string }
	decode(t, rec, &doc)

	for i := 1; i <= 2; i++ {
		if rec := c.do("GET", "/api/v1/documents/"+doc.ID, nil); rec.Code != 200 {
			t.Fatalf("details: %d %s", rec.Code, rec.Body)
		}
		var n int
		if err := e.st.DB().QueryRow(`SELECT COUNT(*) FROM audit_event WHERE type = 'document_opened'`).Scan(&n); err != nil || n != i {
			t.Fatalf("document_opened after %d calls: %d %v", i, n, err)
		}
	}
	// Lista nie zapisuje zdarzeń audytu.
	if rec := c.do("GET", "/api/v1/documents", nil); rec.Code != 200 {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	var n int
	_ = e.st.DB().QueryRow(`SELECT COUNT(*) FROM audit_event WHERE type LIKE 'document_%'`).Scan(&n)
	if n != 2 {
		t.Fatalf("list must not audit: %d", n)
	}
}

func TestDocumentListAndFilters(t *testing.T) {
	e := newEnv(t)
	c := e.client(t)
	setup(t, c)
	// Zegar testowy: 2026-11-01. Różne kategorie, terminy i treści metadanych.
	for _, spec := range []struct {
		title, category, until, tags, issuer string
	}{
		{"Paszport", "identity", "", "wyjazd", "MSZ"},
		{"Gwarancja pralki", "warranty", "2026-11-05", "", "Sklep"},
		{"Polisa mieszkaniowa", "insurance", "2026-11-20", "dom", "PZU"},
		{"Umowa najmu", "contract", "", "mieszkanie", "Zarządca"},
	} {
		rec := uploadDoc(t, c, map[string]string{
			"title": spec.title, "category": spec.category, "validUntil": spec.until,
			"tags": spec.tags, "issuer": spec.issuer,
		}, "plik.pdf", pdfContent(spec.title))
		if rec.Code != 201 {
			t.Fatalf("upload %s: %d %s", spec.title, rec.Code, rec.Body)
		}
	}

	// Pełna lista: 4 dokumenty, posortowane po terminie (bez terminu na końcu).
	var list []documentOut
	decode(t, c.do("GET", "/api/v1/documents", nil), &list)
	if len(list) != 4 || list[0].Title != "Gwarancja pralki" || list[1].Title != "Polisa mieszkaniowa" {
		t.Fatalf("list order: %+v", list)
	}

	// q szuka po tytule, wystawcy i tagach.
	decode(t, c.do("GET", "/api/v1/documents?q=pralki", nil), &list)
	if len(list) != 1 || list[0].Title != "Gwarancja pralki" {
		t.Fatalf("q by title: %+v", list)
	}
	decode(t, c.do("GET", "/api/v1/documents?q=zarz%C4%85dca", nil), &list)
	if len(list) != 1 || list[0].Title != "Umowa najmu" {
		t.Fatalf("q by issuer: %+v", list)
	}
	decode(t, c.do("GET", "/api/v1/documents?q=wyjazd", nil), &list)
	if len(list) != 1 || list[0].Title != "Paszport" {
		t.Fatalf("q by tag: %+v", list)
	}

	// category i expiring_within (zegar: 2026-11-01; Gwarancja 11-05, Polisa 11-20).
	decode(t, c.do("GET", "/api/v1/documents?category=insurance", nil), &list)
	if len(list) != 1 || list[0].Title != "Polisa mieszkaniowa" {
		t.Fatalf("category filter: %+v", list)
	}
	decode(t, c.do("GET", "/api/v1/documents?expiring_within=14", nil), &list)
	if len(list) != 1 || list[0].Title != "Gwarancja pralki" {
		t.Fatalf("expiring within 14: %+v", list)
	}
	decode(t, c.do("GET", "/api/v1/documents?expiring_within=19", nil), &list)
	if len(list) != 2 || list[0].Title != "Gwarancja pralki" || list[1].Title != "Polisa mieszkaniowa" {
		t.Fatalf("expiring within 19: %+v", list)
	}
	if rec := c.do("GET", "/api/v1/documents?expiring_within=nie", nil); rec.Code != 422 || errCode(t, rec) != "invalid_input" {
		t.Fatalf("bad expiring_within: %d %s", rec.Code, rec.Body)
	}
	if rec := c.do("GET", "/api/v1/documents?category=sekrety", nil); rec.Code != 422 || errCode(t, rec) != "invalid_input" {
		t.Fatalf("bad category: %d %s", rec.Code, rec.Body)
	}
}

func TestDocumentPatchPermissions(t *testing.T) {
	e := newEnv(t)
	admin := e.client(t)
	setup(t, admin)
	member := e.memberClient(t, admin, "ola")

	// Admin wgrywa zwykły dokument.
	rec := uploadDoc(t, admin, map[string]string{"title": "Polisa", "category": "insurance"}, "p.pdf", pdfContent("x"))
	var doc documentOut
	decode(t, rec, &doc)

	// Członek edytuje zwykłe pola.
	if rec := member.do("PATCH", "/api/v1/documents/"+doc.ID, map[string]any{"title": "Polisa 2027", "notes": "Przedłużona"}); rec.Code != 200 {
		t.Fatalf("member patch: %d %s", rec.Code, rec.Body)
	}
	var patched documentOut
	decode(t, member.do("GET", "/api/v1/documents/"+doc.ID, nil), &patched)
	if patched.Title != "Polisa 2027" || patched.Notes != "Przedłużona" {
		t.Fatalf("patched: %+v", patched)
	}

	// Członek nie zmienia sensitive (403).
	if rec := member.do("PATCH", "/api/v1/documents/"+doc.ID, map[string]any{"sensitive": true}); rec.Code != 403 || errCode(t, rec) != "forbidden" {
		t.Fatalf("member sensitive patch: %d %s", rec.Code, rec.Body)
	}

	// Admin oznacza dokument jako wrażliwy; członek przestaje go widzieć.
	if rec := admin.do("PATCH", "/api/v1/documents/"+doc.ID, map[string]any{"sensitive": true}); rec.Code != 200 {
		t.Fatalf("admin sensitive patch: %d %s", rec.Code, rec.Body)
	}
	if rec := member.do("GET", "/api/v1/documents/"+doc.ID, nil); rec.Code != 404 || errCode(t, rec) != "not_found" {
		t.Fatalf("member get sensitive: %d %s", rec.Code, rec.Body)
	}
	if rec := member.do("GET", "/api/v1/documents/"+doc.ID+"/file", nil); rec.Code != 404 {
		t.Fatalf("member download sensitive: %d", rec.Code)
	}
	if rec := member.do("PATCH", "/api/v1/documents/"+doc.ID, map[string]any{"title": "X"}); rec.Code != 404 {
		t.Fatalf("member patch sensitive: %d", rec.Code)
	}
	var list []documentOut
	decode(t, member.do("GET", "/api/v1/documents", nil), &list)
	if len(list) != 0 {
		t.Fatalf("member list must hide sensitive: %+v", list)
	}
	decode(t, admin.do("GET", "/api/v1/documents", nil), &list)
	if len(list) != 1 || !list[0].Sensitive {
		t.Fatalf("admin list shows sensitive: %+v", list)
	}

	// Niepoprawna data w PATCH → 422, dane bez zmian.
	if rec := admin.do("PATCH", "/api/v1/documents/"+doc.ID, map[string]any{"validUntil": "30-02-2026"}); rec.Code != 422 {
		t.Fatalf("bad date patch: %d %s", rec.Code, rec.Body)
	}
	// Nieznany dokument → 404.
	if rec := admin.do("PATCH", "/api/v1/documents/nope", map[string]any{"title": "X"}); rec.Code != 404 {
		t.Fatalf("patch unknown: %d", rec.Code)
	}
}

func TestDocumentDeleteRemovesFile(t *testing.T) {
	e := newEnv(t)
	admin := e.client(t)
	setup(t, admin)
	member := e.memberClient(t, admin, "ola")

	rec := uploadDoc(t, admin, map[string]string{"title": "Rachunek", "category": "other"}, "r.pdf", pdfContent("r"))
	var doc documentOut
	decode(t, rec, &doc)
	matches, _ := filepath.Glob(filepath.Join(e.filesDir, "documents", "*.bin"))
	if len(matches) != 1 {
		t.Fatalf("file before delete: %v", matches)
	}

	// Członek usuwa zwykły dokument: 204, wiersz i plik znikają.
	if rec := member.do("DELETE", "/api/v1/documents/"+doc.ID, nil); rec.Code != 204 {
		t.Fatalf("member delete: %d %s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(matches[0]); !os.IsNotExist(err) {
		t.Fatalf("file must be removed: %v", err)
	}
	if rec := admin.do("GET", "/api/v1/documents/"+doc.ID, nil); rec.Code != 404 {
		t.Fatalf("after delete: %d %s", rec.Code, rec.Body)
	}

	// Dokument wrażliwy usunie tylko administrator (dla członka jest niewidoczny).
	rec = uploadDoc(t, admin, map[string]string{"title": "Paszport", "category": "identity", "sensitive": "true"}, "s.pdf", pdfContent("s"))
	decode(t, rec, &doc)
	if rec := member.do("DELETE", "/api/v1/documents/"+doc.ID, nil); rec.Code != 404 {
		t.Fatalf("member delete sensitive: %d", rec.Code)
	}
	if rec := admin.do("DELETE", "/api/v1/documents/"+doc.ID, nil); rec.Code != 204 {
		t.Fatalf("admin delete sensitive: %d %s", rec.Code, rec.Body)
	}
	if rec := admin.do("DELETE", "/api/v1/documents/nope", nil); rec.Code != 404 {
		t.Fatalf("delete unknown: %d", rec.Code)
	}
}

func TestDocumentUploadLimits(t *testing.T) {
	e := newEnv(t)
	c := e.client(t)
	setup(t, c)

	// Za duży plik: ciało nad limit MaxBytesReadera albo treść nad limit serwisu → 413.
	huge := make([]byte, documents.MaxFileSize+2<<20)
	for i := range huge {
		huge[i] = 'a'
	}
	copy(huge, "%PDF-1.4\n")
	rec := uploadDoc(t, c, map[string]string{"title": "Za duży", "category": "other"}, "duzy.pdf", huge)
	if rec.Code != 413 || errCode(t, rec) != "too_large" {
		t.Fatalf("huge file: %d %s", rec.Code, rec.Body)
	}

	// Zły typ po węchu: tekst podszyty pod PDF (bez %PDF-) → 415 unsupported_type.
	rec = uploadDoc(t, c, map[string]string{"title": "Tekst", "category": "other"}, "tekst.pdf", []byte("To zdecydowanie nie jest dokument PDF ani obraz."))
	if rec.Code != 415 || errCode(t, rec) != "unsupported_type" {
		t.Fatalf("bad type: %d %s", rec.Code, rec.Body)
	}

	// Nie-multipart content type → 415 unsupported_media_type.
	if rec := c.do("POST", "/api/v1/documents", map[string]string{"title": "x"}); rec.Code != 415 || errCode(t, rec) != "unsupported_media_type" {
		t.Fatalf("json upload: %d %s", rec.Code, rec.Body)
	}

	// Brak pola file → 422 invalid_input.
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("title", "Bez pliku")
	_ = w.WriteField("category", "other")
	_ = w.Close()
	req := httptest.NewRequest("POST", "/api/v1/documents", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	for k, v := range c.cookies {
		req.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	req.Header.Set("X-CSRF-Token", c.csrf)
	rec2 := httptest.NewRecorder()
	c.h.ServeHTTP(rec2, req)
	if rec2.Code != 422 || errCode(t, rec2) != "invalid_input" {
		t.Fatalf("missing file: %d %s", rec2.Code, rec2.Body)
	}
}

func TestDocumentHouseholdIsolation(t *testing.T) {
	e := newEnv(t)
	a := e.client(t)
	setup(t, a)
	rec := uploadDoc(t, a, map[string]string{"title": "Sekrety gospodarstwa A", "category": "contract"}, "a.pdf", pdfContent("a"))
	var doc documentOut
	decode(t, rec, &doc)

	// Gospodarstwo B: własny admin, obce dokumenty są nieosiągalne (404) i niewidoczne na liście.
	b := e.secondHouseholdClient(t)
	if rec := b.do("GET", "/api/v1/documents/"+doc.ID, nil); rec.Code != 404 || errCode(t, rec) != "not_found" {
		t.Fatalf("B get A's doc: %d %s", rec.Code, rec.Body)
	}
	if rec := b.do("GET", "/api/v1/documents/"+doc.ID+"/file", nil); rec.Code != 404 {
		t.Fatalf("B download A's doc: %d", rec.Code)
	}
	if rec := b.do("PATCH", "/api/v1/documents/"+doc.ID, map[string]any{"title": "X"}); rec.Code != 404 {
		t.Fatalf("B patch A's doc: %d", rec.Code)
	}
	if rec := b.do("DELETE", "/api/v1/documents/"+doc.ID, nil); rec.Code != 404 {
		t.Fatalf("B delete A's doc: %d", rec.Code)
	}
	var list []documentOut
	decode(t, b.do("GET", "/api/v1/documents", nil), &list)
	if len(list) != 0 {
		t.Fatalf("B list: %+v", list)
	}
	// Żadne zdarzenie audytu dokumentów nie powstało w gospodarstwie B.
	var n int
	if err := e.st.DB().QueryRow(`SELECT COUNT(*) FROM audit_event WHERE household_id = 'hB' AND type LIKE 'document_%'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("B document audit rows: %d %v", n, err)
	}
}

func TestDocumentQuotaAndUsage(t *testing.T) {
	e := newEnv(t)
	a := e.client(t)
	setup(t, a)
	b := e.secondHouseholdClient(t)

	// Domyślnie quota=0 -> brak limitu (quotaBytes: null).
	var usage struct {
		FilesBytes int64  `json:"filesBytes"`
		QuotaBytes *int64 `json:"quotaBytes"`
	}
	rec := a.do("GET", "/api/v1/household/usage", nil)
	if rec.Code != 200 {
		t.Fatalf("usage: %d %s", rec.Code, rec.Body)
	}
	decode(t, rec, &usage)
	if usage.FilesBytes != 0 || usage.QuotaBytes != nil {
		t.Fatalf("default usage: %+v", usage)
	}

	// Przy quota=0 duży upload (~25 MB) przechodzi bez przeszkód.
	bigPDF := append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte("A"), 24<<20)...)
	rec = uploadDoc(t, a, map[string]string{"title": "Duży", "category": "other"}, "big.pdf", bigPDF)
	if rec.Code != 201 {
		t.Fatalf("25MB upload with quota=0: %d %s", rec.Code, rec.Body)
	}
	var bigDoc documentOut
	decode(t, rec, &bigDoc)
	if rec := a.do("DELETE", "/api/v1/documents/"+bigDoc.ID, nil); rec.Code != 204 {
		t.Fatalf("delete big doc: %d", rec.Code)
	}

	// Ustawiamy limit na rozmiar jednego małego PDF + 5 B.
	small := pdfContent("quota-1")
	limit := int64(len(small) + 5)
	e.docs.SetQuota(limit)

	rec = uploadDoc(t, a, map[string]string{"title": "Pierwszy", "category": "other"}, "q1.pdf", small)
	if rec.Code != 201 {
		t.Fatalf("upload within quota: %d %s", rec.Code, rec.Body)
	}
	var doc1 documentOut
	decode(t, rec, &doc1)

	// GET /household/usage zwraca bieżące użycie i limit.
	decode(t, a.do("GET", "/api/v1/household/usage", nil), &usage)
	if usage.FilesBytes != doc1.Size || usage.QuotaBytes == nil || *usage.QuotaBytes != limit {
		t.Fatalf("usage after upload: %+v", usage)
	}

	// Przekroczenie limitu -> 413 quota_exceeded z usedBytes/quotaBytes, brak pliku na dysku.
	rec = uploadDoc(t, a, map[string]string{"title": "Drugi", "category": "other"}, "q2.pdf", small)
	if rec.Code != 413 {
		t.Fatalf("expected 413, got %d %s", rec.Code, rec.Body)
	}
	var qerr struct {
		Code       string `json:"code"`
		UsedBytes  int64  `json:"usedBytes"`
		QuotaBytes int64  `json:"quotaBytes"`
	}
	decode(t, rec, &qerr)
	if qerr.Code != "quota_exceeded" || qerr.UsedBytes != doc1.Size || qerr.QuotaBytes != limit {
		t.Fatalf("quota error body: %+v", qerr)
	}
	entries, err := os.ReadDir(filepath.Join(e.filesDir, "documents"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("rejected upload must not leave file on disk: %d files", len(entries))
	}

	// Izolacja gospodarstw: B ma własny limit i nie widzi plików A.
	decode(t, b.do("GET", "/api/v1/household/usage", nil), &usage)
	if usage.FilesBytes != 0 {
		t.Fatalf("household B should have 0 used bytes, got %d", usage.FilesBytes)
	}
	if rec := uploadDoc(t, b, map[string]string{"title": "B1", "category": "other"}, "b1.pdf", small); rec.Code != 201 {
		t.Fatalf("household B upload within its own quota: %d %s", rec.Code, rec.Body)
	}

	// DELETE dokumentu A zwalnia miejsce i kolejny upload w A przechodzi.
	if rec := a.do("DELETE", "/api/v1/documents/"+doc1.ID, nil); rec.Code != 204 {
		t.Fatalf("delete doc1: %d", rec.Code)
	}
	if rec := uploadDoc(t, a, map[string]string{"title": "Po usunięciu", "category": "other"}, "q3.pdf", small); rec.Code != 201 {
		t.Fatalf("upload after delete: %d %s", rec.Code, rec.Body)
	}
}
