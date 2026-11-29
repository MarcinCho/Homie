// Pliki dokumentów: węch typu po treści, ponowny zapis obrazów (usuwa EXIF/GPS),
// generowanie klucza storage i dyskowa parteria FilesDir/documents/. Nazwa oryginalna
// nigdy nie trafia na dysk — na dysku jest wyłącznie losowy identyfikator.
package documents

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http" // wyłącznie http.DetectContentType: czysta klasyfikacja bajtów treści pliku
	"os"
	"path/filepath"
	"regexp"
)

// storageKeyRe opisuje klucz generowany przez newStorageKey; Files odmawia każdej innej
// ścieżki, więc żaden ciąg z danych wejściowych nie może stać się ścieżką na dysku.
var storageKeyRe = regexp.MustCompile(`^documents/[0-9a-f]{32}\.bin$`)

// newStorageKey losuje klucz storage: documents/<32 znaki hex z crypto/rand>.bin.
func newStorageKey() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "documents/" + hex.EncodeToString(buf) + ".bin", nil
}

// sha256Hex liczy SHA-256 tekstu jawnego pliku PO przetworzeniu (zapis w metadanych).
func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// processFile rozpoznaje typ wyłącznie po treści (http.DetectContentType na pierwszych
// 512 bajtach — typ deklarowany przez klienta jest ignorowany) i przetwarza plik:
// obrazy są dekodowane i zapisywane od nowa standardową biblioteką, co usuwa EXIF/GPS,
// a PDF zostaje bez zmian (świadome ograniczenie: metadane PDF zostają — opis w threat-model.md).
func processFile(content []byte) (processed []byte, contentType string, err error) {
	head := content
	if len(head) > sniffLen {
		head = head[:sniffLen]
	}
	switch sniffed := http.DetectContentType(head); sniffed {
	case "application/pdf":
		return content, sniffed, nil
	case "image/jpeg":
		out, err := reencodeImage(content, jpeg.DecodeConfig, jpeg.Decode, func(img image.Image, w *bytes.Buffer) error {
			return jpeg.Encode(w, img, &jpeg.Options{Quality: jpegQuality})
		})
		if err != nil {
			return nil, "", err
		}
		return out, sniffed, nil
	case "image/png":
		out, err := reencodeImage(content, png.DecodeConfig, png.Decode, func(img image.Image, w *bytes.Buffer) error {
			return png.Encode(w, img)
		})
		if err != nil {
			return nil, "", err
		}
		return out, sniffed, nil
	default:
		return nil, "", ErrUnsupported
	}
}

// reencodeImage dekoduje obraz (po sprawdzeniu liczby pikseli w nagłówku) i zapisuje go
// od nowa podanym koderem. Obraz nie do zdekodowania to ErrUnsupported (415), a nagłówek
// obiecujący absurdalnie dużo pikseli to ErrTooLarge (bomba dekompresji).
func reencodeImage(content []byte,
	config func(io.Reader) (image.Config, error),
	decode func(io.Reader) (image.Image, error),
	encode func(image.Image, *bytes.Buffer) error,
) ([]byte, error) {
	// Nagłówek czytamy przed dekoderem: gdy jest nielosowy lub uszkodzony, dekodowanie
	// i tak padnie, a liczby pikseli pilnujemy, zanim dekoder zacznie alokować pamięć.
	cfg, err := config(bytes.NewReader(content))
	if err != nil {
		return nil, ErrUnsupported
	}
	if int64(cfg.Width)*int64(cfg.Height) > maxPixels {
		return nil, ErrTooLarge
	}
	img, err := decode(bytes.NewReader(content))
	if err != nil {
		return nil, ErrUnsupported
	}
	var out bytes.Buffer
	if err := encode(img, &out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// Files zapisuje i czyta szyfrogramy pod katalogiem plików (FilesDir). Klucz storage
// generuje wyłącznie newStorageKey, a Files i tak sprawdza wzorzec — dane wejściowe
// nigdy nie stają się ścieżką na dysku.
type Files struct {
	dir string
}

func NewFiles(dir string) *Files { return &Files{dir: dir} }

// Save zapisuje szyfrogram pod kluczem storage: katalogi 0700, plik 0600.
// Zapis tymczasowy + rename — kopia zapasowa, która taruje katalog plików przy
// działającym serwerze, widzi albo stary, albo cały nowy plik, nigdy w połowie.
func (f *Files) Save(key string, data []byte) error {
	p, err := f.path(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// Read wczytuje szyfrogram.
func (f *Files) Read(key string) ([]byte, error) {
	p, err := f.path(key)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(p)
}

// Delete usuwa plik; brak pliku nie jest błędem (usuwamy best effort po usunięciu wiersza).
func (f *Files) Delete(key string) error {
	p, err := f.path(key)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// path skleka klucz storage z katalogiem plików po sprawdzeniu wzorca.
func (f *Files) path(key string) (string, error) {
	if !storageKeyRe.MatchString(key) {
		return "", errors.New("documents: invalid storage key")
	}
	return filepath.Join(f.dir, filepath.FromSlash(key)), nil
}
