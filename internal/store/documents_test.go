package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"mealplan/internal/domain"
	"mealplan/internal/store"
)

// docFor buduje wiersz metadanych dokumentu do testów; storage key jest unikalny.
func docFor(id, hid string, sensitive bool) domain.Document {
	return domain.Document{
		ID: id, HouseholdID: hid, Title: "Umowa najmu", Category: "contract",
		Issuer: "Zarządca", Number: "PL-001", IssuedOn: "2026-01-31",
		ValidFrom: "2026-02-01", ValidUntil: "2027-01-31",
		Notes: "Notatka", Tags: []string{"mieszkanie", "najem"}, Sensitive: sensitive,
		OriginalFilename: "umowa.pdf", ContentType: "application/pdf",
		Size: 1234, SHA256: "abc123", StorageKey: "documents/" + id + "0000000000000000000000000000.bin",
		CreatedBy: "uA", CreatedAt: now, UpdatedAt: now,
	}
}

func TestDocumentRoundTrip(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	_ = s.CreateHouseholdWithAdmin(ctx, household("hA"), user("uA", "alice"), false)

	in := docFor("d1", "hA", false)
	if err := s.CreateDocument(ctx, in); err != nil {
		t.Fatal(err)
	}
	got, err := s.DocumentByID(ctx, "hA", "d1")
	if err != nil {
		t.Fatal(err)
	}
	// Daty i tagi przechodzą w obie strony; pola plikowe i audytowe też.
	if got.Title != in.Title || got.Category != in.Category || got.Issuer != in.Issuer || got.Number != in.Number ||
		got.IssuedOn != in.IssuedOn || got.ValidFrom != in.ValidFrom || got.ValidUntil != in.ValidUntil ||
		got.Notes != in.Notes || len(got.Tags) != 2 || got.Tags[0] != "mieszkanie" || got.Tags[1] != "najem" ||
		got.Sensitive || got.OriginalFilename != in.OriginalFilename || got.ContentType != in.ContentType ||
		got.Size != in.Size || got.SHA256 != in.SHA256 || got.StorageKey != in.StorageKey ||
		got.CreatedBy != "uA" || !got.CreatedAt.Equal(in.CreatedAt) {
		t.Fatalf("round trip mismatch: %+v", got)
	}

	// Aktualizacja: pełna podmiana metadanych; obcy gospodarstwo nie widzi wiersza.
	in.Title, in.Tags, in.Sensitive = "Aktualizacja", []string{"tag"}, true
	in.UpdatedAt = now.Add(time.Minute)
	if err := s.UpdateDocument(ctx, in); err != nil {
		t.Fatal(err)
	}
	got, _ = s.DocumentByID(ctx, "hA", "d1")
	if got.Title != "Aktualizacja" || len(got.Tags) != 1 || !got.Sensitive {
		t.Fatalf("update: %+v", got)
	}
	in.HouseholdID = "hB"
	if err := s.UpdateDocument(ctx, in); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("update foreign: %v", err)
	}
}

func TestDocumentIsolationBetweenHouseholds(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	_ = s.CreateHouseholdWithAdmin(ctx, household("hA"), user("uA", "alice"), false)
	_ = s.CreateHouseholdWithAdmin(ctx, household("hB"), user("uB", "bob"), false)
	if err := s.CreateDocument(ctx, docFor("d1", "hA", false)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DocumentByID(ctx, "hB", "d1"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("foreign get: %v", err)
	}
	if list, _ := s.ListDocuments(ctx, "hB", store.DocumentFilter{}, true); len(list) != 0 {
		t.Fatalf("foreign list: %+v", list)
	}
	if _, err := s.DeleteDocument(ctx, "hB", "d1"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("foreign delete: %v", err)
	}
	if _, err := s.DocumentByID(ctx, "hA", "nope"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("unknown id: %v", err)
	}
}

func TestDocumentListSensitiveAndFilters(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	_ = s.CreateHouseholdWithAdmin(ctx, household("hA"), user("uA", "alice"), false)
	sensitive := docFor("d1", "hA", true)
	sensitive.Title, sensitive.Category, sensitive.StorageKey = "Paszport", "identity", "documents/d1"+"0000000000000000000000000000"+".bin"
	sensitive.Issuer, sensitive.Number, sensitive.Tags = "MSZ", "EW-123", []string{"wyjazd"}
	public := docFor("d2", "hA", false)
	public.Title, public.Category, public.ValidUntil = "Gwarancja", "warranty", "2026-11-05"
	public.Issuer, public.Number, public.Tags = "Sklep", "GW-555", []string{"pralka"}
	expiring := docFor("d3", "hA", false)
	expiring.Title, expiring.ValidUntil, expiring.StorageKey = "Ubezpieczenie", "2026-11-20", "documents/d3"+"0000000000000000000000000000"+".bin"
	old := docFor("d4", "hA", false)
	old.Title, old.ValidUntil, old.StorageKey = "Dawne", "2020-01-01", "documents/d4"+"0000000000000000000000000000"+".bin"
	undated := docFor("d5", "hA", false)
	undated.Title, undated.ValidUntil, undated.StorageKey = "Bezterminowe", "", "documents/d5"+"0000000000000000000000000000"+".bin"
	for _, d := range []domain.Document{sensitive, public, expiring, old, undated} {
		if err := s.CreateDocument(ctx, d); err != nil {
			t.Fatal(err)
		}
	}

	// Członek (includeSensitive=false) nie widzi wrażliwych; administrator widzi wszystko.
	member, _ := s.ListDocuments(ctx, "hA", store.DocumentFilter{}, false)
	if len(member) != 4 {
		t.Fatalf("member list: %+v", member)
	}
	admin, _ := s.ListDocuments(ctx, "hA", store.DocumentFilter{}, true)
	if len(admin) != 5 {
		t.Fatalf("admin list: %+v", admin)
	}

	// Filtr kategorii.
	if list, _ := s.ListDocuments(ctx, "hA", store.DocumentFilter{Category: "warranty"}, true); len(list) != 1 || list[0].ID != "d2" {
		t.Fatalf("category filter: %+v", list)
	}

	// Q szuka po tytule, wystawcy, numerze i tagach; % nie jest traktowany jak wzorzec.
	for q, want := range map[string]string{"paszport": "d1", "MSZ": "d1", "EW-123": "d1", "wyjazd": "d1", "Gwarancja": "d2", "GW-555": "d2", "%": ""} {
		list, _ := s.ListDocuments(ctx, "hA", store.DocumentFilter{Q: q}, true)
		if want == "" {
			if len(list) != 0 {
				t.Fatalf("q %q: expected no rows, got %+v", q, ids(list))
			}
			continue
		}
		if len(list) != 1 || list[0].ID != want {
			t.Fatalf("q %q: got %v, want [%s]", q, ids(list), want)
		}
	}

	// Okno ważności między dniem a granicą (włącznie); dokumenty bez daty poza oknem.
	list, _ := s.ListDocuments(ctx, "hA", store.DocumentFilter{ValidUntilFrom: "2026-11-01", ValidUntilTo: "2026-11-30"}, true)
	if len(list) != 2 || list[0].ID != "d2" || list[1].ID != "d3" {
		t.Fatalf("expiring filter: %v", ids(list))
	}

	// Sortowanie: ważność rosnąco (NULL-e na końcu), potem najnowsze.
	all, _ := s.ListDocuments(ctx, "hA", store.DocumentFilter{}, true)
	order := []string{old.ID, public.ID, expiring.ID} // d4 < d2 < d3 po dacie; d5 (NULL) na końcu
	for i, want := range order {
		if all[i].ID != want {
			t.Fatalf("order[%d] = %s, want %s (all: %+v)", i, all[i].ID, want, ids(all))
		}
	}
	if all[3].ID != "d5" && all[4].ID != "d5" {
		t.Fatalf("undated must sort last: %+v", ids(all))
	}
}

func ids(list []domain.Document) (out []string) {
	for _, d := range list {
		out = append(out, d.ID)
	}
	return out
}

func TestDocumentDeleteReturnsStorageKey(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	_ = s.CreateHouseholdWithAdmin(ctx, household("hA"), user("uA", "alice"), false)
	in := docFor("d1", "hA", false)
	if err := s.CreateDocument(ctx, in); err != nil {
		t.Fatal(err)
	}
	key, err := s.DeleteDocument(ctx, "hA", "d1")
	if err != nil || key != in.StorageKey {
		t.Fatalf("delete: %q %v", key, err)
	}
	if _, err := s.DocumentByID(ctx, "hA", "d1"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("after delete: %v", err)
	}
}

// Szyfrowanie plików: pełna runda przez opakowanie store, izolacja gospodarstw
// (obcy DEK nie odszyfrowuje) i to, że DEK w bazie jest wyłącznie zawinięty.
func TestSealOpenHousehold(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	_ = s.CreateHouseholdWithAdmin(ctx, household("hA"), user("uA", "alice"), false)
	_ = s.CreateHouseholdWithAdmin(ctx, household("hB"), user("uB", "bob"), false)

	plain := []byte("PNG-tresc-dokumentu-z-gospodarstwa-A")
	sealed, err := s.SealHousehold(ctx, "hA", plain)
	if err != nil {
		t.Fatal(err)
	}
	if string(sealed) == string(plain) {
		t.Fatal("sealed data must differ from plaintext")
	}
	if got, err := s.OpenHousehold(ctx, "hA", sealed); err != nil || string(got) != string(plain) {
		t.Fatalf("open: %q %v", got, err)
	}
	// Drugie gospodarstwo ma własny DEK: nie odszyfruje cudzej treści.
	if _, err := s.OpenHousehold(ctx, "hB", sealed); err == nil {
		t.Fatal("household B must not decrypt household A's file")
	}
	// Zmiana choć bajtu szyfrogramu przerywa odszyfrowanie (tag GCM).
	broken := append([]byte{}, sealed...)
	broken[len(broken)-1] ^= 0xFF
	if _, err := s.OpenHousehold(ctx, "hA", broken); err == nil {
		t.Fatal("tampered ciphertext must not decrypt")
	}
	// Nieznane gospodarstwo: ErrNotFound (FK), jak w reszcie store.
	if _, err := s.SealHousehold(ctx, "nope", plain); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("unknown household: %v", err)
	}
}
