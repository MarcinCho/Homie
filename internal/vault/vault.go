// Package vault przechowuje kryptografię sekretów Homie: KEK (klucz szyfrujący klucze,
// trzymany poza bazą) oraz operacje na DEK-ach gospodarstw i na danych (AES-256-GCM).
// Pakiet nie zna SQL ani HTTP — warstwa store sama decyduje, gdzie wrzyna zawinięte klucze.
//
// Model koperty: KEK zawija DEK-i (WrapDEK/UnwrapDEK), DEK szyfruje dane gospodarstwa
// (Seal/Open). Rotacja KEK-a to rewrap DEK-ów bez dotykania zaszyfrowanych danych.
package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/hkdf"
)

// KeyFileName to plik, w którym trafia wygenerowany awaryjnie KEK (obok bazy SQLite).
const KeyFileName = "homie.key"

// backupInfo oddziela domeny kluczy: klucz kopii zapasowych wyprowadzony z KEK-a
// (HKDF-SHA256) jest inny niż sam KEK, więc wyciek jednego nie ujawnia drugiego.
var backupInfo = []byte("homie-backup-v1")

// Vault trzyma KEK w pamięci procesu. Tworzy go Load.
type Vault struct {
	kek []byte // 32 bajty, nigdy nie trafia do logów ani komunikatów błędów
}

// Options opisuje, skąd wziąć KEK. Priorytet: MasterKey, potem MasterKeyFile,
// na końcu wygenerowany awaryjnie plik KeyDir/homie.key (secure by default, tylko
// gdy AllowGenerate — serwer i tworzenie kopii; odtwarzanie i rotacja muszą dostać
// istniejący klucz, bo świeżo wygenerowany nigdy nie odszyfruje starych danych).
type Options struct {
	MasterKey     string       // HOMIE_MASTER_KEY: base64, dokładnie 32 bajty po dekodowaniu
	MasterKeyFile string       // HOMIE_MASTER_KEY_FILE: plik z base64 (dozwolony biały znak na końcu)
	KeyDir        string       // katalog na wygenerowany homie.key (obok pliku bazy SQLite)
	AllowGenerate bool         // czy wolno wygenerować brakujący klucz (serwer, backup)
	Log           *slog.Logger // logger startowy; ostrzeżenie o wygenerowanym kluczu (może być nil)
}

// Load rozwiązuje KEK według opcji i zwraca sejf. Gdy brak zmiennej i pliku, a wolno
// generować, tworzy KeyDir/homie.key z uprawnieniami 0600 i ostrzega w logu, że klucz
// leży w wolumenie danych. Nieudany zapis tego pliku to błąd startu z instrukcją
// ustawienia HOMIE_MASTER_KEY.
func Load(o Options) (*Vault, error) {
	switch {
	case o.MasterKey != "" && o.MasterKeyFile != "":
		return nil, errors.New("vault: set either HOMIE_MASTER_KEY or HOMIE_MASTER_KEY_FILE, not both")
	case o.MasterKey != "":
		kek, err := decodeMasterKey([]byte(o.MasterKey))
		if err != nil {
			return nil, fmt.Errorf("vault: HOMIE_MASTER_KEY: %w", err)
		}
		return &Vault{kek: kek}, nil
	case o.MasterKeyFile != "":
		raw, err := os.ReadFile(o.MasterKeyFile)
		if err != nil {
			return nil, fmt.Errorf("vault: HOMIE_MASTER_KEY_FILE: %w", err)
		}
		kek, err := decodeMasterKey(raw)
		if err != nil {
			return nil, fmt.Errorf("vault: HOMIE_MASTER_KEY_FILE %s: %w", o.MasterKeyFile, err)
		}
		// Wzmocnienie najlepszego wysiłku: zbyt otwarte uprawnienia zwężamy, a porażki nie
		// przerywają startu (plik może leżeć na systemie plików, gdzie chmod nic nie zmienia).
		_ = os.Chmod(o.MasterKeyFile, 0o600)
		return &Vault{kek: kek}, nil
	}
	// Fallback: homie.key w katalogu klucza. Istniejący plik czytamy zawsze (ważny także
	// dla odtwarzania i rotacji), a brakujący generujemy tylko, gdy wolno — nowy klucz
	// nigdy nie odszyfruje istniejących danych.
	if o.KeyDir == "" {
		return nil, errors.New("vault: no key directory; set HOMIE_MASTER_KEY (base64, 32 bytes) or HOMIE_MASTER_KEY_FILE")
	}
	path := filepath.Join(o.KeyDir, KeyFileName)
	if raw, err := os.ReadFile(path); err == nil {
		kek, derr := decodeMasterKey(raw)
		if derr != nil {
			return nil, fmt.Errorf("vault: %s: %w", path, derr)
		}
		_ = os.Chmod(path, 0o600)
		return &Vault{kek: kek}, nil
	}
	if !o.AllowGenerate {
		return nil, errors.New("vault: no master key configured; set HOMIE_MASTER_KEY (base64, 32 bytes) or HOMIE_MASTER_KEY_FILE")
	}
	return generateKeyFile(o, path)
}

// generateKeyFile tworzy nowy plik z KEK-iem i ostrzega w logu, że klucz leży w wolumenie
// danych (wzmocnienie: przenieść poza wolumen i kopie zapasowe przez HOMIE_MASTER_KEY).
func generateKeyFile(o Options, path string) (*Vault, error) {
	kek := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, kek); err != nil {
		return nil, fmt.Errorf("vault: generate key: %w", err)
	}
	body := base64.StdEncoding.EncodeToString(kek) + "\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		return nil, fmt.Errorf("vault: cannot write %s: %w; set HOMIE_MASTER_KEY (base64, 32 bytes) or HOMIE_MASTER_KEY_FILE to control the key", path, err)
	}
	if o.Log != nil {
		o.Log.Warn("generated new master key in " + path +
			"; set HOMIE_MASTER_KEY (or HOMIE_MASTER_KEY_FILE) to keep the key off the data volume, and back the key up separately from the data")
	}
	return &Vault{kek: kek}, nil
}

// decodeMasterKey dekoduje base64 i wymaga dokładnie 32 bajtów (klucz AES-256).
func decodeMasterKey(raw []byte) ([]byte, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return nil, errors.New("empty key")
	}
	kek, err := base64.StdEncoding.DecodeString(trimmed)
	if err != nil {
		return nil, fmt.Errorf("expected base64: %w", err)
	}
	if len(kek) != 32 {
		return nil, fmt.Errorf("expected 32 bytes after base64 decoding, got %d", len(kek))
	}
	return kek, nil
}

// GenerateDEK zwraca nowy losowy klucz DEK gospodarstwa (32 bajty z crypto/rand).
func GenerateDEK() ([]byte, error) {
	dek := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, dek); err != nil {
		return nil, err
	}
	return dek, nil
}

// WrapDEK zawija DEK kluczem KEK: wynik to nonce || szyfrogram (AES-256-GCM).
// Do bazy trafia wyłącznie taki zawinięty klucz, nigdy sam DEK.
func (v *Vault) WrapDEK(dek []byte) ([]byte, error) { return Seal(v.kek, dek) }

// UnwrapDEK odwija DEK. Obcy lub obrócony KEK daje błąd (niezgodność tagu GCM).
func (v *Vault) UnwrapDEK(wrapped []byte) ([]byte, error) { return Open(v.kek, wrapped) }

// Seal szyfruje dane podanym kluczem (np. DEK-iem gospodarstwa): wynik to nonce || szyfrogram.
// Nonce ma 96 bitów z crypto/rand, unikalny dla każdej operacji.
func Seal(key, plaintext []byte) ([]byte, error) {
	gcm, err := gcm(key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plaintext, nil), nil
}

// Open odszyfrowuje dane zaszyfrowane przez Seal. Pomyłka klucza albo zmiana choć
// jednego bajtu daje błąd — tag GCM weryfikuje całość.
func Open(key, sealed []byte) ([]byte, error) {
	gcm, err := gcm(key)
	if err != nil {
		return nil, err
	}
	if len(sealed) < gcm.NonceSize() {
		return nil, errors.New("vault: malformed encrypted data")
	}
	nonce, ct := sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return nil, errors.New("vault: cannot decrypt with this key")
	}
	return plain, nil
}

// BackupKey wyprowadza osobny klucz do szyfrowania kopii zapasowych: HKDF-SHA256 z KEK-a
// o stałej etykiecie "homie-backup-v1". Dzięki temu klucz kopii różni się od KEK-a
// (separacja domen) i można go podać na inną maszynę bez ujawniania KEK-a.
func (v *Vault) BackupKey() ([]byte, error) {
	key := make([]byte, 32)
	if _, err := io.ReadFull(hkdf.New(sha256.New, v.kek, nil, backupInfo), key); err != nil {
		return nil, err
	}
	return key, nil
}

func gcm(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
