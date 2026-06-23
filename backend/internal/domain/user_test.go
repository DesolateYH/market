package domain

import (
	"errors"
	"testing"
)

func TestNormalizeUsername(t *testing.T) {
	if got := NormalizeUsername("  Alice  "); got != "alice" {
		t.Fatalf("NormalizeUsername = %q", got)
	}
}

func TestValidateUsername(t *testing.T) {
	if err := ValidateUsername("alice_01"); err != nil {
		t.Fatalf("valid username rejected: %v", err)
	}
	for _, bad := range []string{"ab", "has space", "符号", "a@b", ""} {
		if err := ValidateUsername(bad); !errors.Is(err, ErrInvalidUsername) {
			t.Fatalf("expected ErrInvalidUsername for %q, got %v", bad, err)
		}
	}
}

func TestValidatePassword(t *testing.T) {
	if err := ValidatePassword("longenough"); err != nil {
		t.Fatalf("valid password rejected: %v", err)
	}
	if err := ValidatePassword("short"); !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("expected ErrInvalidPassword for short, got %v", err)
	}
	// bcrypt 输入上限 72 字节
	long := make([]byte, 73)
	for i := range long {
		long[i] = 'a'
	}
	if err := ValidatePassword(string(long)); !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("expected ErrInvalidPassword for >72 bytes, got %v", err)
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
