package application

import (
	"context"
	"encoding/json"
	"testing"

	"market-backend/internal/domain"
)

// 内存假 FlagStore
type fakeFlags struct{ m map[string]json.RawMessage }

func newFakeFlags() *fakeFlags { return &fakeFlags{m: map[string]json.RawMessage{}} }
func (f *fakeFlags) Get(_ context.Context, key string) (json.RawMessage, bool, error) {
	v, ok := f.m[key]
	return v, ok, nil
}
func (f *fakeFlags) Set(_ context.Context, key string, value json.RawMessage) error {
	f.m[key] = value
	return nil
}

func TestEnsurePassphraseAdmin_EmptyDBCreatesAdmin(t *testing.T) {
	us := newFakeUserStore()
	flags := newFakeFlags()
	ctx := context.Background()

	id, err := EnsurePassphraseAdmin(ctx, us, flags, "admin12345")
	if err != nil {
		t.Fatalf("EnsurePassphraseAdmin: %v", err)
	}
	if id != BootstrapAdminID {
		t.Fatalf("expected fixed admin id, got %q", id)
	}
	admin, found, _ := us.GetByID(ctx, BootstrapAdminID)
	if !found || admin.Role != domain.RoleAdmin || admin.Name == "" {
		t.Fatalf("admin not created: %+v found=%v", admin, found)
	}

	svc := NewAuthService(AuthServiceArgs{Users: us, Sessions: newFakeSessionStore()})
	if _, _, err := svc.Login(ctx, "admin12345", LoginContext{}); err != nil {
		t.Fatalf("admin should log in with default passphrase: %v", err)
	}
}

func TestEnsurePassphraseAdmin_LegacyAdminResetOnce(t *testing.T) {
	us := newFakeUserStore()
	flags := newFakeFlags()
	ctx := context.Background()
	// 遗留 admin：固定 ID、空 name、旧口令。
	us.seed(t, BootstrapAdminID, "", "old-admin-pw", domain.RoleAdmin)

	if _, err := EnsurePassphraseAdmin(ctx, us, flags, "admin12345"); err != nil {
		t.Fatalf("EnsurePassphraseAdmin: %v", err)
	}
	admin, _, _ := us.GetByID(ctx, BootstrapAdminID)
	if admin.Name == "" {
		t.Fatalf("legacy admin name should be backfilled")
	}
	svc := NewAuthService(AuthServiceArgs{Users: us, Sessions: newFakeSessionStore()})
	if _, _, err := svc.Login(ctx, "admin12345", LoginContext{}); err != nil {
		t.Fatalf("legacy admin should log in with admin12345: %v", err)
	}

	// admin 改了自己的口令后，再次引导不得覆盖回 admin12345（标记已置）。
	_ = svc.ChangePassphrase(ctx, BootstrapAdminID, "admin12345", "my-own-pw")
	if _, err := EnsurePassphraseAdmin(ctx, us, flags, "admin12345"); err != nil {
		t.Fatalf("second EnsurePassphraseAdmin: %v", err)
	}
	if _, _, err := svc.Login(ctx, "admin12345", LoginContext{}); err == nil {
		t.Fatalf("admin12345 should no longer work after admin changed it")
	}
	if _, _, err := svc.Login(ctx, "my-own-pw", LoginContext{}); err != nil {
		t.Fatalf("admin's own passphrase should work: %v", err)
	}
}
