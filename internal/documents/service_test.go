package documents_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mealplan/internal/auth"
	"mealplan/internal/documents"
	"mealplan/internal/domain"
	"mealplan/internal/store"
	"mealplan/internal/store/storetest"
	"mealplan/internal/vault"
)

var now = time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)

// testVault buduje sejf z ustalonym KEK-iem — powtarzalnie w testach (jak w store_test).
func testVault(t *testing.T) *vault.Vault {
	t.Helper()
	raw := make([]byte, 32)
	for i := range raw {
		raw[i] = byte(i + 1)
	}
	v, err := vault.Load(vault.Options{MasterKey: base64.StdEncoding.EncodeToString(raw)})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func newSvc(t *testing.T) (svc *documents.Service, files *documents.Files, st *store.Store, filesDir string) {
	t.Helper()
	st = store.New(storetest.Open(t)).WithVault(testVault(t))
	filesDir = t.TempDir()
	files = documents.NewFiles(filesDir)
	err := st.CreateHouseholdWithAdmin(context.Background(),
		domain.Household{ID: "hA", Name: "Dom"}, domain.User{ID: "uA", Login: "alice", PasswordHash: "x", DisplayName: "A"}, false)
	if err != nil {
		t.Fatal(err)
	}
	return documents.New(st, files, st, func() time.Time { return now }), files, st, filesDir
}

// admin i member to widzowie tego samego gospodarstwa z różnymi rolami.
func viewers() (admin, member documents.Viewer) {
	return documents.Viewer{HouseholdID: "hA", UserID: "uA", Admin: true}, documents.Viewer{HouseholdID: "hA", UserID: "uB"}
}

func uploadInput() documents.UploadInput {
	return documents.UploadInput{
		Title: "  Ubezpieczenie mieszkania  ", Category: "insurance", Issuer: " PZU ",
		ValidFrom: "2026-01-01", ValidUntil: "2027-01-01", Notes: "Polisa podstawowa",
		Tags: []string{"dom", " ubezpieczenie ", "dom"}, Sensitive: false,
		Filename: "polisa.pdf", Content: []byte("%PDF-1.4\n%wlasna-tresc\n"),
	}
}

// minimalPNG zwraca poprawny obraz PNG 2x1.
func minimalPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// minimalJPEG zwraca poprawny obraz JPEG 8x8.
func minimalJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// pngChunk buduje poprawny chunk PNG (długość, typ, dane, CRC).
func pngChunk(typ string, data []byte) []byte {
	out := make([]byte, 4, 12+len(typ)+len(data))
	out[0], out[1], out[2], out[3] = byte(len(data)>>24), byte(len(data)>>16), byte(len(data)>>8), byte(len(data))
	out = append(out, typ...)
	out = append(out, data...)
	crc := crc32.ChecksumIEEE(append(append([]byte{}, typ...), data...))
	return append(out, byte(crc>>24), byte(crc>>16), byte(crc>>8), byte(crc))
}

// pngWithText dokleja przed IEND chunk tEXt z sekretną treścią (z poprawnym CRC,
// inaczej dekoder odrzuci plik).
func pngWithText(t *testing.T, pngBytes []byte, text string) []byte {
	t.Helper()
	iend := bytes.LastIndex(pngBytes, []byte("IEND"))
	if iend < 0 {
		t.Fatal("no IEND chunk")
	}
	out := append([]byte{}, pngBytes[:iend-4]...) // -4: długość chunku IEND przed typem
	out = append(out, pngChunk("tEXt", []byte("Comment\x00"+text))...)
	return append(out, pngBytes[iend-4:]...)
}

// jpegWithEXIF wstawia po SOI segment APP1 z nagłówkiem Exif i znacznikiem GPS.
// Dekoder standardowej biblioteki pomija segmenty APP1, więc plik pozostaje poprawny.
func jpegWithEXIF(t *testing.T, jpgBytes []byte, marker string) []byte {
	t.Helper()
	payload := []byte("Exif\x00\x00" + marker)
	seg := make([]byte, 0, 4+len(payload))
	seg = append(seg, 0xFF, 0xE1)
	seg = append(seg, byte((len(payload)+2)>>8), byte(len(payload)+2)) // długość segmentu (razem z polem długości)
	seg = append(seg, payload...)
	out := append([]byte{0xFF, 0xD8}, seg...) // SOI + APP1
	return append(out, jpgBytes[2:]...)       // reszta oryginału bez SOI
}

func TestUploadNormalizesAndStoresEncryptedFile(t *testing.T) {
	ctx := context.Background()
	svc, files, _, filesDir := newSvc(t)
	admin, _ := viewers()

	in := uploadInput()
	d, err := svc.Upload(ctx, admin, in)
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "Ubezpieczenie mieszkania" || d.Issuer != "PZU" || d.Category != "insurance" {
		t.Fatalf("metadata: %+v", d)
	}
	if len(d.Tags) != 2 || d.Tags[0] != "dom" || d.Tags[1] != "ubezpieczenie" {
		t.Fatalf("tags: %v", d.Tags)
	}
	if d.HouseholdID != "hA" || d.CreatedBy != "uA" || d.Size != int64(len(in.Content)) {
		t.Fatalf("ownership/size: %+v", d)
	}
	// StorageKey: documents/<32 znaki hex>.bin — losowy, nie z danych wejściowych.
	if !strings.HasPrefix(d.StorageKey, "documents/") || !strings.HasSuffix(d.StorageKey, ".bin") {
		t.Fatalf("storage key shape: %q", d.StorageKey)
	}
	if n := len(d.StorageKey) - len("documents/") - len(".bin"); n != 32 {
		t.Fatalf("storage key must carry 32 hex chars, got %d (%q)", n, d.StorageKey)
	}
	sum := sha256.Sum256(in.Content)
	if d.SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("sha256: %s", d.SHA256)
	}
	// Plik na dysku: szyfrogram, nie jawny tekst; uprawnienia 0600.
	sealed, err := files.Read(d.StorageKey)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("wlasna-tresc")) {
		t.Fatal("plaintext must not land on disk")
	}
	info, err := os.Stat(filepath.Join(filesDir, filepath.FromSlash(d.StorageKey)))
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 {
		t.Fatalf("file mode: %v", info.Mode())
	}
	// Runda odwrotna: Open odszyfrowuje dokładnie tę treść.
	_, plain, err := svc.Open(ctx, admin, d.ID)
	if err != nil || !bytes.Equal(plain, in.Content) {
		t.Fatalf("open: %v %q", err, plain)
	}
}

// Węch typów: typ wynika wyłącznie z treści (serwis dostaje same bajty — deklaracji
// klienta nie ma), a obcy typ i obraz nie do zdekodowania to ErrUnsupported.
func TestUploadSniffsContent(t *testing.T) {
	ctx := context.Background()
	svc, _, _, _ := newSvc(t)
	admin, _ := viewers()

	pngBytes, jpgBytes := minimalPNG(t), minimalJPEG(t)
	in := uploadInput()
	in.Filename, in.Content = "obraz.png", pngBytes
	d, err := svc.Upload(ctx, admin, in)
	if err != nil || d.ContentType != "image/png" {
		t.Fatalf("png: %v %s", err, d.ContentType)
	}
	in.Filename, in.Content = "zdjecie.jpg", jpgBytes
	d, err = svc.Upload(ctx, admin, in)
	if err != nil || d.ContentType != "image/jpeg" {
		t.Fatalf("jpeg: %v %s", err, d.ContentType)
	}
	for name, content := range map[string][]byte{
		"text file":   []byte("Zwykły tekst, na pewno nie dokument graficzny."),
		"cut-off png": pngBytes[:8],
		"cut-off jpg": jpgBytes[:6],
	} {
		in.Filename, in.Content = "plik.bin", content
		if _, err := svc.Upload(ctx, admin, in); !errors.Is(err, documents.ErrUnsupported) {
			t.Errorf("%s: expected ErrUnsupported, got %v", name, err)
		}
	}
}

// EXIF strip: JPEG z doklejonym APP1/EXIF i PNG z chunkiem tEXt wracają z ponownego
// zapisu — bez metadanych, z zachowanymi wymiarami obrazu.
func TestUploadStripsImageMetadata(t *testing.T) {
	ctx := context.Background()
	svc, _, _, _ := newSvc(t)
	admin, _ := viewers()

	in := uploadInput()
	in.Filename, in.Content = "foto.jpg", jpegWithEXIF(t, minimalJPEG(t), "GPS:52.2319 N 21.0067 E")
	d, err := svc.Upload(ctx, admin, in)
	if err != nil {
		t.Fatal(err)
	}
	_, plain, err := svc.Open(ctx, admin, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(plain, []byte("GPS:52.2319")) || bytes.Contains(plain, []byte("Exif")) {
		t.Fatal("JPEG must be re-saved without EXIF/GPS")
	}
	if cfg, err := jpeg.DecodeConfig(bytes.NewReader(plain)); err != nil || cfg.Width != 8 || cfg.Height != 8 {
		t.Fatalf("re-encoded jpeg must keep dimensions: %+v %v", cfg, err)
	}

	secret := "tajne-metadane-z-chmury"
	in.Filename, in.Content = "obraz.png", pngWithText(t, minimalPNG(t), secret)
	d, err = svc.Upload(ctx, admin, in)
	if err != nil {
		t.Fatal(err)
	}
	_, plain, err = svc.Open(ctx, admin, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(plain, []byte(secret)) {
		t.Fatal("PNG must be re-saved without text chunks")
	}
	if cfg, err := png.DecodeConfig(bytes.NewReader(plain)); err != nil || cfg.Width != 2 || cfg.Height != 1 {
		t.Fatalf("re-encoded png must keep dimensions: %+v %v", cfg, err)
	}
}

// PDF zostaje bez zmian (świadome ograniczenie: metadane PDF zostają — threat-model.md).
func TestUploadKeepsPDFBytesIntact(t *testing.T) {
	ctx := context.Background()
	svc, _, _, _ := newSvc(t)
	admin, _ := viewers()
	in := uploadInput()
	d, err := svc.Upload(ctx, admin, in)
	if err != nil || d.ContentType != "application/pdf" {
		t.Fatalf("upload: %v %s", err, d.ContentType)
	}
	_, plain, err := svc.Open(ctx, admin, d.ID)
	if err != nil || !bytes.Equal(plain, in.Content) {
		t.Fatalf("pdf must pass through unchanged: %v", err)
	}
}

func TestUploadValidation(t *testing.T) {
	ctx := context.Background()
	svc, _, _, _ := newSvc(t)
	admin, member := viewers()

	mutate := map[string]func(*documents.UploadInput){
		"empty title":       func(i *documents.UploadInput) { i.Title = "  " },
		"long title":        func(i *documents.UploadInput) { i.Title = strings.Repeat("a", 201) },
		"unknown category":  func(i *documents.UploadInput) { i.Category = "sekrety" },
		"empty category":    func(i *documents.UploadInput) { i.Category = "" },
		"long issuer":       func(i *documents.UploadInput) { i.Issuer = strings.Repeat("a", 201) },
		"long number":       func(i *documents.UploadInput) { i.Number = strings.Repeat("a", 101) },
		"long notes":        func(i *documents.UploadInput) { i.Notes = strings.Repeat("a", 2001) },
		"bad date":          func(i *documents.UploadInput) { i.IssuedOn = "01.02.2026" },
		"impossible date":   func(i *documents.UploadInput) { i.ValidUntil = "2026-02-30" },
		"until before from": func(i *documents.UploadInput) { i.ValidFrom, i.ValidUntil = "2026-05-01", "2026-01-01" },
		"too many tags": func(i *documents.UploadInput) {
			i.Tags = nil
			for n := 0; n < 11; n++ {
				i.Tags = append(i.Tags, "tag"+string(rune('a'+n)))
			}
		},
		"long tag":       func(i *documents.UploadInput) { i.Tags = []string{strings.Repeat("t", 41)} },
		"empty filename": func(i *documents.UploadInput) { i.Filename = " " },
		"long filename":  func(i *documents.UploadInput) { i.Filename = strings.Repeat("f", 256) },
		"no file":        func(i *documents.UploadInput) { i.Content = nil },
		"huge file":      func(i *documents.UploadInput) { i.Content = make([]byte, documents.MaxFileSize+1) },
	}
	for name, m := range mutate {
		in := uploadInput()
		m(&in)
		if _, err := svc.Upload(ctx, admin, in); !errors.Is(err, domain.ErrInvalid) && !errors.Is(err, documents.ErrTooLarge) {
			t.Errorf("%s: expected validation error, got %v", name, err)
		}
	}
	// Znaki sterujące są odrzucane w każdym polu tekstowym.
	for _, m := range []func(*documents.UploadInput){
		func(i *documents.UploadInput) { i.Title = "Umowa\x00najmu" },
		func(i *documents.UploadInput) { i.Issuer = "Zarządca\x07" },
		func(i *documents.UploadInput) { i.Tags = []string{"tag\x00"} },
	} {
		in := uploadInput()
		m(&in)
		if _, err := svc.Upload(ctx, admin, in); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("control characters: expected ErrInvalid, got %v", err)
		}
	}
	// Członek nie oznacza dokumentu jako wrażliwego (403 w handlerze).
	in := uploadInput()
	in.Sensitive = true
	if _, err := svc.Upload(ctx, member, in); !errors.Is(err, auth.ErrForbidden) {
		t.Fatalf("member sensitive upload: %v", err)
	}
}

// Widoczność: członek nie zobaczy dokumentu wrażliwego (ten sam wynik co obcy zasób),
// administrator tak; lista członka pomija wrażliwe; edycja sensitive na dokumencie
// widocznym to 403, a na wrażliwym — jak każda inna operacja — 404.
func TestSensitiveVisibility(t *testing.T) {
	ctx := context.Background()
	svc, _, _, _ := newSvc(t)
	admin, member := viewers()
	in := uploadInput()
	in.Sensitive = true
	d, err := svc.Upload(ctx, admin, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Get(ctx, member, d.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("member get sensitive: %v", err)
	}
	if got, err := svc.Get(ctx, admin, d.ID); err != nil || got.ID != d.ID {
		t.Fatalf("admin get sensitive: %v", err)
	}
	if list, err := svc.List(ctx, member, documents.ListFilter{}); err != nil || len(list) != 0 {
		t.Fatalf("member list: %v %+v", err, list)
	}
	if list, err := svc.List(ctx, admin, documents.ListFilter{}); err != nil || len(list) != 1 {
		t.Fatalf("admin list: %v %+v", err, list)
	}
	// Członek nie zmienia sensitive na dokumencie WIDOCZNYM (403)…
	visibleDoc, err := svc.Upload(ctx, admin, uploadInput())
	if err != nil {
		t.Fatal(err)
	}
	sensitive := true
	if _, err := svc.Update(ctx, member, visibleDoc.ID, documents.UpdateInput{Sensitive: &sensitive}); !errors.Is(err, auth.ErrForbidden) {
		t.Fatalf("member sensitive patch on visible doc: %v", err)
	}
	// …a dokumentu wrażliwego nie widzi także przy próbie zmiany sensitive: dostaje 404
	// jak dla obcego zasobu — 403 zdradzałoby samo istnienie dokumentu.
	if _, err := svc.Update(ctx, member, d.ID, documents.UpdateInput{Sensitive: &sensitive}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("member patch sensitive doc: %v", err)
	}
	// Zwykłe pola członek edytuje bez przeszkód — poza dokumentem wrażliwym (404).
	title := "Zmienione"
	if _, err := svc.Update(ctx, member, d.ID, documents.UpdateInput{Title: &title}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("member patch sensitive doc: %v", err)
	}
	if err := svc.Delete(ctx, member, d.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("member delete sensitive doc: %v", err)
	}
	if err := svc.Delete(ctx, admin, d.ID); err != nil {
		t.Fatalf("admin delete: %v", err)
	}
}

func TestUpdateMetadataAndClearDates(t *testing.T) {
	ctx := context.Background()
	svc, _, _, _ := newSvc(t)
	admin, _ := viewers()
	d, err := svc.Upload(ctx, admin, uploadInput())
	if err != nil {
		t.Fatal(err)
	}
	// Zmiana kilku pól naraz, czyszczenie dat pustym tekstem.
	until, issued := "", ""
	notes, title := "Przedłużona polisa", "Polisa 2027"
	up, err := svc.Update(ctx, admin, d.ID, documents.UpdateInput{Title: &title, ValidUntil: &until, IssuedOn: &issued, Notes: &notes, Tags: []string{"dom"}})
	if err != nil {
		t.Fatal(err)
	}
	if up.Title != "Polisa 2027" || up.ValidUntil != "" || up.IssuedOn != "" || up.Notes != notes || len(up.Tags) != 1 {
		t.Fatalf("update: %+v", up)
	}
	if got, _ := svc.Get(ctx, admin, d.ID); got.ValidUntil != "" || !got.UpdatedAt.Equal(up.UpdatedAt) {
		t.Fatalf("get after update: %+v", got)
	}
	// Niepoprawna data po poprawce jest odrzucana, stara wartość zostaje.
	bad := "nie-datą"
	if _, err := svc.Update(ctx, admin, d.ID, documents.UpdateInput{ValidFrom: &bad}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("bad date patch: %v", err)
	}
	if got, _ := svc.Get(ctx, admin, d.ID); got.ValidFrom != "2026-01-01" {
		t.Fatalf("failed patch must not change data: %+v", got)
	}
}

func TestListExpiringWithin(t *testing.T) {
	ctx := context.Background()
	svc, _, _, _ := newSvc(t)
	admin, _ := viewers()
	// Dokumenty o różnych terminach względem „dziś" zegara testowego (2026-11-01).
	for _, vd := range []struct{ id, until string }{
		{"d1", "2026-11-01"}, // dziś
		{"d2", "2026-11-15"}, // granica okna 14 dni (włącznie)
		{"d3", "2026-12-15"}, // poza oknem
		{"d4", ""},           // bez terminu
	} {
		in := uploadInput()
		in.Title, in.ValidUntil = "Dokument "+vd.id, vd.until
		in.Content = []byte("%PDF-1.4\n" + vd.id + "\n")
		if _, err := svc.Upload(ctx, admin, in); err != nil {
			t.Fatal(err)
		}
	}
	days := 14
	list, err := svc.List(ctx, admin, documents.ListFilter{ExpiringWithinDays: &days})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Title != "Dokument d1" || list[1].Title != "Dokument d2" {
		t.Fatalf("expiring within 14: %+v", list)
	}
	days = 365
	if list, _ = svc.List(ctx, admin, documents.ListFilter{ExpiringWithinDays: &days}); len(list) != 3 {
		t.Fatalf("expiring within 365: %+v", list)
	}
	// Wyszukiwanie i nieznana kategoria przechodzą przez serwis.
	if list, _ = svc.List(ctx, admin, documents.ListFilter{Q: "d3"}); len(list) != 1 {
		t.Fatalf("q filter: %+v", list)
	}
	if _, err := svc.List(ctx, admin, documents.ListFilter{Category: "niema"}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("unknown category: %v", err)
	}
	negative := -1
	if _, err := svc.List(ctx, admin, documents.ListFilter{ExpiringWithinDays: &negative}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("negative window: %v", err)
	}
}

// Awaria INSERT-u nie zostawia pliku-sieroty na dysku (best effort cleanup).
func TestUploadCleansUpWhenInsertFails(t *testing.T) {
	ctx := context.Background()
	svc, _, st, filesDir := newSvc(t)
	admin, _ := viewers()
	if _, err := svc.Upload(ctx, admin, uploadInput()); err != nil {
		t.Fatal(err)
	}
	// Drugi upload nie przejdzie: zamykamy połączenie z bazą (INSERT zawsze się nie uda).
	if err := st.DB().Close(); err != nil {
		t.Fatal(err)
	}
	in := uploadInput()
	in.Title = "Nie wejdzie"
	if _, err := svc.Upload(ctx, admin, in); err == nil {
		t.Fatal("expected insert failure after closing the DB")
	}
	entries, err := os.ReadDir(filepath.Join(filesDir, "documents"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 { // tylko plik pierwszego (udanego) dokumentu
		t.Fatalf("failed upload must not leave a file behind: %d files", len(entries))
	}
}

// Audyt: szczegóły zapisują document_opened, download document_downloaded (z gospodarstwem
// i autorem z sesji); lista nie zapisuje nic.
func TestAuditEventsOnGetAndOpen(t *testing.T) {
	ctx := context.Background()
	svc, _, st, _ := newSvc(t)
	admin, member := viewers()
	d, err := svc.Upload(ctx, admin, uploadInput())
	if err != nil {
		t.Fatal(err)
	}
	assertAudit(t, st, 0, "list must not audit")
	if _, err := svc.Get(ctx, admin, d.ID); err != nil {
		t.Fatal(err)
	}
	assertAudit(t, st, 1, "details must audit document_opened")
	if _, _, err := svc.Open(ctx, member, d.ID); err != nil {
		t.Fatal(err)
	}
	assertAudit(t, st, 2, "download must audit document_downloaded")
	// Zdarzenia mają gospodarstwo i użytkownika z widza. Odpytujemy po typach, nie
	// „ostatnie”: dwa zdarzenia w tej samej sekundzie mają równe znaczniki czasu,
	// a identyfikatory zdarzeń audytu są losowe, więc kolejność byłaby losowa.
	eventOf := func(typ string) (string, string) {
		var hid, uid string
		// Rebind: testy biegają też na Postgresie, który nie zna „?” — store udostępnia Rebind.
		q := st.DB().Rebind(`SELECT household_id, user_id FROM audit_event WHERE type = ?`)
		if err := st.DB().QueryRow(q, typ).Scan(&hid, &uid); err != nil {
			t.Fatal(err)
		}
		return hid, uid
	}
	if hid, uid := eventOf(domain.AuditDocumentOpened); hid != "hA" || uid != "uA" {
		t.Fatalf("document_opened event: %s %s", hid, uid)
	}
	if hid, uid := eventOf(domain.AuditDocumentDownloaded); hid != "hA" || uid != "uB" {
		t.Fatalf("document_downloaded event: %s %s", hid, uid)
	}
}

func assertAudit(t *testing.T, st *store.Store, want int, what string) {
	t.Helper()
	var n int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM audit_event WHERE type IN ('document_opened', 'document_downloaded')`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != want {
		t.Fatalf("%s: audit events %d, want %d", what, n, want)
	}
}

func TestUploadQuotaAndUsage(t *testing.T) {
	ctx := context.Background()
	svc, _, st, filesDir := newSvc(t)
	admin, _ := viewers()

	// Bez limitu (quota=0): Usage zwraca quotaBytes == nil.
	used, quota, err := svc.Usage(ctx, admin)
	if err != nil || used != 0 || quota != nil {
		t.Fatalf("unlimited usage: used=%d quota=%v err=%v", used, quota, err)
	}

	pdf := []byte("%PDF-1.4\n1234567890\n")
	limit := int64(len(pdf) + 5)
	svc.SetQuota(limit)

	d1, err := svc.Upload(ctx, admin, uploadInput())
	if err != nil {
		t.Fatalf("first upload within quota: %v", err)
	}
	used, quota, err = svc.Usage(ctx, admin)
	if err != nil || used != d1.Size || quota == nil || *quota != limit {
		t.Fatalf("usage after upload: used=%d quota=%v err=%v", used, quota, err)
	}

	// Drugi upload przekracza limit -> ErrQuota, brak sieroty na dysku, zdarzenie audytu.
	in2 := uploadInput()
	in2.Title = "Za duży"
	in2.Content = pdf
	_, err = svc.Upload(ctx, admin, in2)
	var qe *documents.QuotaError
	if !errors.Is(err, documents.ErrQuota) || !errors.As(err, &qe) {
		t.Fatalf("expected ErrQuota/QuotaError, got %v", err)
	}
	if qe.UsedBytes != d1.Size || qe.QuotaBytes != limit {
		t.Fatalf("QuotaError fields: %+v", qe)
	}
	entries, err := os.ReadDir(filepath.Join(filesDir, "documents"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("rejected upload must not write file to disk: %d files", len(entries))
	}
	var auditCount int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM audit_event WHERE type = 'quota_exceeded' AND household_id = 'hA' AND user_id = 'uA'`).Scan(&auditCount); err != nil || auditCount != 1 {
		t.Fatalf("quota_exceeded audit count=%d err=%v", auditCount, err)
	}

	// DELETE zwalnia miejsce i kolejny upload przechodzi.
	if err := svc.Delete(ctx, admin, d1.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Upload(ctx, admin, in2); err != nil {
		t.Fatalf("upload after delete should succeed: %v", err)
	}
}
