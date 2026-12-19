package apperr

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"
)

func TestErrorIsJSON(t *testing.T) {
	e := New(KindNotFound, "no such bug")

	var got Error
	if err := json.Unmarshal([]byte(e.Error()), &got); err != nil {
		t.Fatalf("Error() is not valid JSON: %v", err)
	}
	if got.Kind != KindNotFound || got.Message != "no such bug" {
		t.Fatalf("round trip mismatch: %+v", got)
	}
}

func TestWrap(t *testing.T) {
	if Wrap(nil) != nil {
		t.Fatal("Wrap(nil) must be nil")
	}

	plain := Wrap(errors.New("boom"))
	if plain.Kind != KindInternal || plain.Message != "boom" {
		t.Fatalf("plain error: %+v", plain)
	}

	orig := New(KindInvalid, "bad input")
	if Wrap(fmt.Errorf("ctx: %w", orig)) != orig {
		t.Fatal("wrapped *Error must pass through unchanged")
	}
}
