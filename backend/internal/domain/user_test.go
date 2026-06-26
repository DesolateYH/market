package domain

import (
	"errors"
	"testing"
)

func TestValidateName(t *testing.T) {
	if err := ValidateName("  老王  "); err != nil {
		t.Fatalf("valid name rejected: %v", err)
	}
	if err := ValidateName(""); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("expected ErrInvalidName for empty, got %v", err)
	}
	if err := ValidateName("   "); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("expected ErrInvalidName for blank, got %v", err)
	}
	long := make([]rune, 65)
	for i := range long {
		long[i] = 'a'
	}
	if err := ValidateName(string(long)); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("expected ErrInvalidName for >64 runes, got %v", err)
	}
}

func TestValidatePassphrase(t *testing.T) {
	if err := ValidatePassphrase("admin12345"); err != nil {
		t.Fatalf("valid passphrase rejected: %v", err)
	}
	if err := ValidatePassphrase("12345"); !errors.Is(err, ErrInvalidPassphrase) {
		t.Fatalf("expected ErrInvalidPassphrase for <6, got %v", err)
	}
	long := make([]byte, 73)
	for i := range long {
		long[i] = 'a'
	}
	if err := ValidatePassphrase(string(long)); !errors.Is(err, ErrInvalidPassphrase) {
		t.Fatalf("expected ErrInvalidPassphrase for >72 bytes, got %v", err)
	}
}

func TestRoleNormalized(t *testing.T) {
	if RoleAdmin.Normalized() != RoleAdmin {
		t.Fatal("admin should stay admin")
	}
	if Role("garbage").Normalized() != RoleUser {
		t.Fatal("unknown role should normalize to user")
	}
}
