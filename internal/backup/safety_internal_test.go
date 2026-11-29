package backup

// Test wewnętrzny (package backup): buduje archiwum ręcznie, żeby sprawdzić obronę
// przed ścieżkami wychodzącymi poza katalog docelowy (Zip-Slip) przy wypakowywaniu.
import (
	"archive/tar"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRestoreRejectsUnsafePaths(t *testing.T) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../evil.txt", "/etc/evil", "files/../../evil.txt", "db/mealplan.db"} {
		// Zbuduj tar z jedną złośliwą pozycją.
		var tarBuf bytes.Buffer
		tw := tar.NewWriter(&tarBuf)
		content := []byte("złośliwa treść")
		if err := tw.WriteHeader(&tar.Header{Name: name, Size: int64(len(content))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(content); err != nil {
			t.Fatal(err)
		}
		if err := tw.Close(); err != nil {
			t.Fatal(err)
		}
		plainPath := filepath.Join(t.TempDir(), "plain.tar")
		if err := os.WriteFile(plainPath, tarBuf.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(t.TempDir(), "archiwum.homiebak")
		sum := sha256.Sum256(tarBuf.Bytes())
		if _, err := encryptArchive(plainPath, int64(tarBuf.Len()), sum[:], out, key); err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(t.TempDir(), "odtworzone")
		if _, err := Restore(out, dst, key); err == nil {
			t.Fatalf("restore must reject entry %q", name)
		} else if !strings.Contains(err.Error(), "archive") && !strings.Contains(err.Error(), "backup") {
			t.Fatalf("entry %q: unexpected error %v", name, err)
		}
		// Nic nie mogło wylądować poza katalogiem docelowym.
		if _, err := os.Stat(filepath.Join(dst, "..", "evil.txt")); err == nil {
			t.Fatalf("entry %q escaped the target directory", name)
		}
	}
}
