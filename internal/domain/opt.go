package domain

import (
	"bytes"
	"encoding/json"
)

// Opt[T] rozróżnia w żądaniu PATCH trzy stany pola: pominięte (Set=false),
// jawny null (Null=true) i wartość. Jedna definicja dla wszystkich modułów —
// wcześniej ten sam pomysł istniał w trzech kopiach: Opt w finance,
// optField w httpapi/payments i optString/optInt w httpapi/tasks.
type Opt[T any] struct {
	Set   bool
	Null  bool
	Value T
}

// UnmarshalJSON woła się tylko dla pól obecnych w JSON — puste pole zostawia
// Opt nietknięte (Set=false), jawny null ustawia Null z wartością zerową.
func (o *Opt[T]) UnmarshalJSON(data []byte) error {
	o.Set = true
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		o.Null = true
		var zero T
		o.Value = zero
		return nil
	}
	o.Null = false
	return json.Unmarshal(data, &o.Value)
}
