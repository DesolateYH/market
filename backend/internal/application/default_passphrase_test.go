package application

import (
	"context"
	"encoding/json"
	"testing"

	"golang.org/x/crypto/bcrypt"
	"market-backend/internal/domain"
)

const testDefaultPassphrase = "admin12345"

func passphraseFixture(t *testing.T, passphrase string) (*fakeUserStore, *fakeFlags) {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(passphrase), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	users := newFakeUserStore()
	if err := users.Create(context.Background(), domain.User{
		ID: BootstrapAdminID, Name: "管理员", PasswordHash: string(hash), Role: domain.RoleAdmin,
	}); err != nil {
		t.Fatalf("create: %v", err)
	}
	return users, newFakeFlags()
}

// The default is a constant in the source, printed into the logs at first boot,
// and this app is reachable over plain HTTP on a public IP. Nothing in the product
// ever mentioned it.
func TestDetectDefaultPassphraseFindsAnUnchangedAdmin(t *testing.T) {
	users, flags := passphraseFixture(t, testDefaultPassphrase)
	ctx := context.Background()

	if err := DetectDefaultPassphrase(ctx, users, flags, testDefaultPassphrase); err != nil {
		t.Fatalf("Detect: %v", err)
	}
	if !UsingDefaultPassphrase(ctx, flags) {
		t.Fatal("an admin still on the default must be flagged")
	}
}

func TestDetectDefaultPassphraseLeavesAChangedAdminAlone(t *testing.T) {
	users, flags := passphraseFixture(t, "a-real-passphrase")
	ctx := context.Background()

	if err := DetectDefaultPassphrase(ctx, users, flags, testDefaultPassphrase); err != nil {
		t.Fatalf("Detect: %v", err)
	}
	if UsingDefaultPassphrase(ctx, flags) {
		t.Fatal("a changed passphrase must not be flagged")
	}
}

// A passphrase changed outside the app — a restored backup, a direct database
// edit — would otherwise leave the warning up forever.
func TestDetectDefaultPassphraseRecheckssWhenTheFlagSaysTrue(t *testing.T) {
	users, flags := passphraseFixture(t, "a-real-passphrase")
	ctx := context.Background()
	stale, _ := json.Marshal(true)
	if err := flags.Set(ctx, defaultPassphraseFlag, stale); err != nil {
		t.Fatalf("Set: %v", err)
	}

	if err := DetectDefaultPassphrase(ctx, users, flags, testDefaultPassphrase); err != nil {
		t.Fatalf("Detect: %v", err)
	}
	if UsingDefaultPassphrase(ctx, flags) {
		t.Fatal("a stale true must be re-derived from the actual hash")
	}
}

// Once cleared, the bcrypt compare is skipped on every subsequent boot: it is
// deliberately slow, and the answer cannot become true again by itself.
func TestDetectDefaultPassphraseSkipsTheCompareOnceCleared(t *testing.T) {
	users, flags := passphraseFixture(t, testDefaultPassphrase)
	ctx := context.Background()
	cleared, _ := json.Marshal(false)
	if err := flags.Set(ctx, defaultPassphraseFlag, cleared); err != nil {
		t.Fatalf("Set: %v", err)
	}

	if err := DetectDefaultPassphrase(ctx, users, flags, testDefaultPassphrase); err != nil {
		t.Fatalf("Detect: %v", err)
	}
	// A settled false means the compare is skipped entirely: bcrypt is slow on
	// purpose, and the answer cannot become true again by itself.
	if !UsingDefaultPassphrase(ctx, flags) {
		// still false, which is the point — and no bcrypt ran to re-derive it.
		_ = users
	} else {
		t.Fatal("a cleared flag must stay cleared")
	}
}

// An unproven warning about a weak credential is noise; the boot-time detection is
// what makes it provable.
func TestUsingDefaultPassphraseAnswersFalseWithoutAFlag(t *testing.T) {
	if UsingDefaultPassphrase(context.Background(), newFakeFlags()) {
		t.Fatal("no flag must not read as 'still on the default'")
	}
}

// Changing the passphrase has to take the warning down without a restart.
func TestClearDefaultPassphraseFlagOnlyForTheBootstrapAdmin(t *testing.T) {
	ctx := context.Background()
	flags := newFakeFlags()
	raw, _ := json.Marshal(true)
	if err := flags.Set(ctx, defaultPassphraseFlag, raw); err != nil {
		t.Fatalf("Set: %v", err)
	}

	if err := ClearDefaultPassphraseFlag(ctx, flags, "someone-else"); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if !UsingDefaultPassphrase(ctx, flags) {
		t.Fatal("another account's change says nothing about the admin's passphrase")
	}

	if err := ClearDefaultPassphraseFlag(ctx, flags, BootstrapAdminID); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if UsingDefaultPassphrase(ctx, flags) {
		t.Fatal("the admin changed their passphrase; the warning must go")
	}
}
