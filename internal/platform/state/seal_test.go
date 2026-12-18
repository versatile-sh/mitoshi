package state

import (
	"bytes"
	"strings"
	"testing"
)

func TestSealerRoundTripBindsTheRow(t *testing.T) {
	t.Parallel()
	s, err := NewSealer([]byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatal(err)
	}
	blob := s.Seal("gho_secret", "row-1")
	if bytes.Contains(blob, []byte("gho_secret")) {
		t.Fatal("ciphertext holds the plaintext")
	}
	if got, err := s.Open(blob, "row-1"); err != nil || got != "gho_secret" {
		t.Fatalf("Open = %q, %v", got, err)
	}
	if _, err := s.Open(blob, "row-2"); err == nil {
		t.Fatal("a value opened under another row")
	}
	blob[len(blob)-1] ^= 1
	if _, err := s.Open(blob, "row-1"); err == nil {
		t.Fatal("a tampered value opened")
	}
}

func TestSealerOpensOlderKeysAfterRotation(t *testing.T) {
	t.Parallel()
	oldSecret := []byte(strings.Repeat("a", 32))
	newSecret := []byte(strings.Repeat("b", 32))
	oldS, _ := NewSealer(oldSecret)
	blob := oldS.Seal("token", "r")
	rotated, err := NewSealer(newSecret, oldSecret)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := rotated.Open(blob, "r"); err != nil || got != "token" {
		t.Fatalf("rotated sealer: %q, %v", got, err)
	}
	if fresh := rotated.Seal("x", "r"); bytes.Equal(fresh[1:1+keyIDLen], blob[1:1+keyIDLen]) {
		t.Fatal("new values must use the new key id")
	}
	lone, _ := NewSealer(newSecret)
	if _, err := lone.Open(blob, "r"); err == nil {
		t.Fatal("a key that was dropped still opened the value")
	}
}

func TestSealerRejectsShortSecret(t *testing.T) {
	t.Parallel()
	if _, err := NewSealer([]byte("short")); err == nil {
		t.Fatal("a short secret was accepted")
	}
}
