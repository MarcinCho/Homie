// Package backup tworzy i odtwarza szyfrowane kopie zapasowe Homie (selfhost/SQLite).
// Archiwum to: nagłówek + kolejne chunki szyfrogramu AES-256-GCM nad strumieniem tar
// (baza z VACUUM INTO + katalog plików). Klucz pochodzi z Vault.BackupKey — poza KEK-iem
// przez separację domen (HKDF-SHA256, info "homie-backup-v1"). Pakiet wykonuje jedynie
// jedno polecenie SQL (VACUUM INTO) na podanym połączeniu i nie zna reszty aplikacji.
package backup

import (
	"archive/tar"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	// ChunkSize to rozmiar tekstu jawnego jednego chunka (8 MiB).
	ChunkSize = 8 << 20
	// FormatVersion to wersja nagłówka archiwum; odtwarzanie przyjmuje tylko swoją.
	FormatVersion = 1

	magic = "HOMIEBAK"
	// noncePrefixLen to losowa część nonce-a; dolne 4 bajty to licznik chunków.
	noncePrefixLen = 8
	tagLen         = 16
)

// headerSize = magic(8) + version(4) + noncePrefix(8) + chunkCount(8) + plainSize(8) + SHA-256(32).
const headerSize = 8 + 4 + noncePrefixLen + 8 + 8 + sha256.Size

// Source opisuje, co trafia do archiwum.
type Source struct {
	DB       *sql.DB // połączenie z bazą SQLite (wykonuje VACUUM INTO)
	DBFile   string  // ścieżka pliku bazy (jego nazwa staje się nazwą wpisu w archiwum)
	FilesDir string  // katalog plików gospodarstw (może nie istnieć = pusty zbiór)
	Out      string  // ścieżka wynikowego pliku .homiebak
	Key      []byte  // klucz z Vault.BackupKey()
}

// Create buduje szyfrowane archiwum: spójna kopia bazy (VACUUM INTO) + pliki, tar
// szyfrowany chunkami po 8 MiB. Zwraca rozmiar zapisanego archiwum.
func Create(ctx context.Context, s Source) (int64, error) {
	if len(s.Key) != 32 {
		return 0, errors.New("backup: a 32-byte backup key is required")
	}
	if s.DB == nil || s.DBFile == "" || s.Out == "" {
		return 0, errors.New("backup: database, database file and output path are required")
	}
	// Spójny zrzut bazy do pliku tymczasowego: VACUUM INTO czyta transakcyjny stan bazy,
	// więc kopia jest spójna także przy działającym serwerze (tryb WAL).
	tmp, err := os.CreateTemp("", "homie-backup-*.db")
	if err != nil {
		return 0, err
	}
	snapshot := tmp.Name()
	_ = tmp.Close()
	_ = os.Remove(snapshot) // VACUUM INTO wymaga nieistniejącej ścieżki
	defer os.Remove(snapshot)
	vacuum := "VACUUM INTO '" + strings.ReplaceAll(snapshot, "'", "''") + "'"
	if _, err := s.DB.ExecContext(ctx, vacuum); err != nil {
		return 0, fmt.Errorf("backup: vacuum: %w", err)
	}

	// Pierwszy przebieg: tar do pliku tymczasowego, po drodze SHA-256 tekstu jawnego.
	plain, err := os.CreateTemp("", "homie-backup-*.tar")
	if err != nil {
		return 0, err
	}
	defer os.Remove(plain.Name())
	size, sum, err := writeTar(plain, snapshot, filepath.Base(s.DBFile), s.FilesDir)
	if closeErr := plain.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return 0, err
	}

	// Drugi przebieg: nagłówek + zaszyfrowane chunki.
	return encryptArchive(plain.Name(), size, sum, s.Out, s.Key)
}

// writeTar zapisuje plik bazy i katalog plików jako tar, zwracając rozmiar i SHA-256.
func writeTar(w *os.File, snapshot, dbName, filesDir string) (int64, []byte, error) {
	h := sha256.New()
	tw := tar.NewWriter(io.MultiWriter(w, h))
	add := func(name, p string, modTime time.Time) error {
		fi, err := os.Stat(p)
		if err != nil {
			return err
		}
		if !fi.Mode().IsRegular() {
			return fmt.Errorf("backup: %s is not a regular file", p)
		}
		if err := tw.WriteHeader(&tar.Header{Name: name, Size: fi.Size(), Mode: int64(fi.Mode().Perm()), ModTime: modTime}); err != nil {
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(tw, f)
		return err
	}
	fi, err := os.Stat(snapshot)
	if err != nil {
		return 0, nil, err
	}
	if err := add(dbName, snapshot, fi.ModTime()); err != nil {
		return 0, nil, err
	}
	// Katalog plików może jeszcze nie istnieć — wtedy archiwum zawiera samą bazę.
	if fi, err := os.Stat(filesDir); err == nil {
		if !fi.IsDir() {
			return 0, nil, fmt.Errorf("backup: %s is not a directory", filesDir)
		}
		err := filepath.WalkDir(filesDir, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.Type().IsRegular() {
				return nil // katalogi i dowiązania pomijamy; pliki zapisujemy płasko w tar
			}
			rel, err := filepath.Rel(filesDir, p)
			if err != nil {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			return add("files/"+filepath.ToSlash(rel), p, info.ModTime())
		})
		if err != nil {
			return 0, nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return 0, nil, err
	}
	if err := tw.Close(); err != nil {
		return 0, nil, err
	}
	fi, err = w.Stat()
	if err != nil {
		return 0, nil, err
	}
	return fi.Size(), h.Sum(nil), nil
}

// encryptArchive dopisuje nagłówek i szyfrogramy. Chunk i ma nonce = losowy prefiks ||
// licznik big-endian (96-bitowy), a bajty nagłówka są AAD każdego chunka — modyfikacja
// nagłówka psze wszystkie chunki naraz.
func encryptArchive(plainPath string, size int64, sum []byte, out string, key []byte) (int64, error) {
	if size <= 0 {
		return 0, errors.New("backup: empty archive")
	}
	chunkCount := uint64((size + ChunkSize - 1) / ChunkSize)
	noncePrefix := make([]byte, noncePrefixLen)
	if _, err := rand.Read(noncePrefix); err != nil {
		return 0, err
	}
	head := buildHeader(noncePrefix, chunkCount, uint64(size), sum)

	gcm, err := gcmOf(key)
	if err != nil {
		return 0, err
	}
	src, err := os.Open(plainPath)
	if err != nil {
		return 0, err
	}
	defer src.Close()
	dst, err := os.OpenFile(out, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return 0, err
	}
	if _, err := dst.Write(head); err != nil {
		_ = dst.Close()
		return 0, err
	}
	var written int64
	buf := make([]byte, ChunkSize)
	for i := uint64(0); i < chunkCount; i++ {
		n, err := io.ReadFull(src, buf)
		if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
			_ = dst.Close()
			return 0, err
		}
		ct := gcm.Seal(nil, chunkNonce(noncePrefix, i), buf[:n], head)
		if _, err := dst.Write(ct); err != nil {
			_ = dst.Close()
			return 0, err
		}
		written += int64(len(ct))
	}
	return written + int64(headerSize), dst.Close()
}

// Restore weryfikuje i rozpakowuje archiwum do katalogu out (tworzony, jeśli trzeba).
// Nigdy nie dotyka katalogu danych aplikacji — ręczne nadpisanie /data to osobna
// procedura opisana w docs/security.md. Zwraca liczbę bajtów tekstu jawnego.
func Restore(archive, out string, key []byte) (int64, error) {
	if len(key) != 32 {
		return 0, errors.New("backup: a 32-byte backup key is required")
	}
	src, err := os.Open(archive)
	if err != nil {
		return 0, err
	}
	defer src.Close()

	head := make([]byte, headerSize)
	if _, err := io.ReadFull(src, head); err != nil {
		return 0, fmt.Errorf("backup: truncated header: %w", err)
	}
	if string(head[:8]) != magic {
		return 0, errors.New("backup: not a Homie backup file")
	}
	if version := binary.BigEndian.Uint32(head[8:12]); version != FormatVersion {
		return 0, fmt.Errorf("backup: unsupported format version %d", version)
	}
	noncePrefix := head[12 : 12+noncePrefixLen]
	chunkCount := binary.BigEndian.Uint64(head[20:28])
	plainSize := binary.BigEndian.Uint64(head[28:36])
	wantSum := head[36:]

	gcm, err := gcmOf(key)
	if err != nil {
		return 0, err
	}
	// Tekst jawny najpierw do pliku tymczasowego: wypakowujemy dopiero po pełnej
	// weryfikacji integralności (SHA-256 z nagłówka), więc uszkodzone archiwum
	// nie zostawia po sobie połowy plików.
	plain, err := os.CreateTemp("", "homie-restore-*.tar")
	if err != nil {
		return 0, err
	}
	defer os.Remove(plain.Name())
	h := sha256.New()
	var done uint64
	for i := uint64(0); i < chunkCount; i++ {
		plainLen := int64(ChunkSize)
		if rest := int64(plainSize) - int64(done); plainLen > rest {
			plainLen = rest
		}
		ct := make([]byte, plainLen+tagLen)
		if _, err := io.ReadFull(src, ct); err != nil {
			_ = plain.Close()
			return 0, fmt.Errorf("backup: truncated chunk %d: %w", i, err)
		}
		pt, err := gcm.Open(nil, chunkNonce(noncePrefix, i), ct, head)
		if err != nil {
			_ = plain.Close()
			return 0, errors.New("backup: cannot decrypt (wrong key or corrupted archive)")
		}
		if _, err := plain.Write(pt); err != nil {
			_ = plain.Close()
			return 0, err
		}
		h.Write(pt)
		done += uint64(plainLen)
	}
	if done != plainSize {
		_ = plain.Close()
		return 0, errors.New("backup: size mismatch between header and chunks")
	}
	var extra [1]byte
	if n, _ := io.ReadFull(src, extra[:]); n == 1 {
		_ = plain.Close()
		return 0, errors.New("backup: trailing data after the last chunk")
	}
	// Porównanie sumy w stałym czasie: suma kontrolna pilnuje spójności całego tekstu.
	if subtle.ConstantTimeCompare(h.Sum(nil), wantSum) != 1 {
		_ = plain.Close()
		return 0, errors.New("backup: checksum mismatch (corrupted archive)")
	}
	if _, err := plain.Seek(0, io.SeekStart); err != nil {
		_ = plain.Close()
		return 0, err
	}
	n, err := extractTar(plain, out)
	if err != nil {
		_ = plain.Close()
		return 0, err
	}
	return n, plain.Close()
}

// extractTar wypakowuje zweryfikowany tar. Ścieżki wychodzące poza katalog docelowy
// (skok przez "..", ścieżki absolutne, obce nazwy wpisów) są odrzucane.
func extractTar(r io.Reader, out string) (int64, error) {
	var written int64
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return written, nil
		}
		if err != nil {
			return written, err
		}
		if hdr.Typeflag != tar.TypeReg {
			return written, fmt.Errorf("backup: unexpected entry type %q in archive", string(hdr.Typeflag))
		}
		name := filepath.ToSlash(hdr.Name)
		if name == "" || strings.Contains(name, "\x00") {
			return written, errors.New("backup: invalid entry name in archive")
		}
		var target string
		if strings.HasPrefix(name, "files/") {
			clean := path.Clean(strings.TrimPrefix(name, "files/"))
			if clean == ".." || clean == "." || strings.HasPrefix(clean, "../") {
				return written, fmt.Errorf("backup: unsafe entry %q in archive", name)
			}
			target = filepath.Join(out, "files", filepath.FromSlash(clean))
		} else {
			// Jeden wpis bazy, o nazwie pliku z kopii (np. mealplan.db).
			if strings.Contains(name, "/") {
				return written, fmt.Errorf("backup: unexpected entry %q in archive", name)
			}
			target = filepath.Join(out, name)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return written, err
		}
		f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			return written, err
		}
		n, err := io.Copy(f, tr)
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return written, err
		}
		written += n
	}
}

// buildHeader składa nagłówek archiwum (kolejność pól opisana przy headerSize).
func buildHeader(noncePrefix []byte, chunkCount, plainSize uint64, sum []byte) []byte {
	head := make([]byte, headerSize)
	copy(head, magic)
	binary.BigEndian.PutUint32(head[8:12], FormatVersion)
	copy(head[12:12+noncePrefixLen], noncePrefix)
	binary.BigEndian.PutUint64(head[20:28], chunkCount)
	binary.BigEndian.PutUint64(head[28:36], plainSize)
	copy(head[36:], sum)
	return head
}

// chunkNonce składa nonce chunka: losowy prefiks archiwum + licznik big-endian.
// Unikalność daje para (prefiks, licznik); nonce ma pełne 96 bitów.
func chunkNonce(noncePrefix []byte, counter uint64) []byte {
	nonce := make([]byte, 12)
	copy(nonce, noncePrefix)
	binary.BigEndian.PutUint32(nonce[8:12], uint32(counter))
	return nonce
}

func gcmOf(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
