package httpapi_test

import (
	"encoding/base64"
	"testing"

	"mealplan/internal/vault"
)

// testVault buduje sejf z ustalonym KEK-iem testowym: endpointy sekretów (klucz
// OpenRouter) od tej zmiany wymagają sejfu także w testach.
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
