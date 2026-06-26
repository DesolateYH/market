package application

import (
	"context"
	"errors"
	"testing"

	"market-backend/internal/domain"
)

func strptr(s string) *string            { return &s }
func roleptr(r domain.Role) *domain.Role { return &r }

func newAccountServiceForTest() (*AccountService, *fakeUserStore) {
	us := newFakeUserStore()
	return NewAccountService(us), us
}

func TestAccountService_CreateValidatesAndHashes(t *testing.T) {
	svc, us := newAccountServiceForTest()
	ctx := context.Background()

	acc, err := svc.Create(ctx, CreateAccountInput{Name: "老王", Role: domain.RoleUser, Passphrase: "secret-1"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if acc.ID == "" || acc.Name != "老王" || acc.Role != domain.RoleUser {
		t.Fatalf("unexpected account: %+v", acc)
	}
	if acc.PasswordHash != "" {
		t.Fatalf("hash must not leak: %q", acc.PasswordHash)
	}
	stored, _, _ := us.GetByID(ctx, acc.ID)
	if stored.PasswordHash == "" || stored.PasswordHash == "secret-1" {
		t.Fatalf("passphrase not hashed: %q", stored.PasswordHash)
	}

	// 名字非法
	if _, err := svc.Create(ctx, CreateAccountInput{Name: "  ", Role: domain.RoleUser, Passphrase: "secret-1"}); !errors.Is(err, domain.ErrInvalidName) {
		t.Fatalf("expected ErrInvalidName, got %v", err)
	}
	// 口令太短
	if _, err := svc.Create(ctx, CreateAccountInput{Name: "x", Role: domain.RoleUser, Passphrase: "123"}); !errors.Is(err, domain.ErrInvalidPassphrase) {
		t.Fatalf("expected ErrInvalidPassphrase, got %v", err)
	}
	// 口令撞已有
	if _, err := svc.Create(ctx, CreateAccountInput{Name: "y", Role: domain.RoleUser, Passphrase: "secret-1"}); !errors.Is(err, domain.ErrPassphraseTaken) {
		t.Fatalf("expected ErrPassphraseTaken, got %v", err)
	}
}

func TestAccountService_ListMasksHash(t *testing.T) {
	svc, us := newAccountServiceForTest()
	ctx := context.Background()
	us.seed(t, "a1", "管理员", "admin12345", domain.RoleAdmin)
	list, err := svc.List(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("List = %+v err=%v", list, err)
	}
	if list[0].PasswordHash != "" {
		t.Fatalf("hash leaked in list: %q", list[0].PasswordHash)
	}
}

func TestAccountService_UpdateNameRolePassphrase(t *testing.T) {
	svc, us := newAccountServiceForTest()
	ctx := context.Background()
	us.seed(t, "a1", "管理员", "admin12345", domain.RoleAdmin)
	us.seed(t, "u1", "老王", "user-secret", domain.RoleUser)

	// 改名
	if err := svc.Update(ctx, "u1", UpdateAccountInput{Name: strptr("小王")}); err != nil {
		t.Fatalf("rename: %v", err)
	}
	got, _, _ := us.GetByID(ctx, "u1")
	if got.Name != "小王" {
		t.Fatalf("name not updated: %+v", got)
	}
	// 重置口令（撞 admin 口令应拒）
	if err := svc.Update(ctx, "u1", UpdateAccountInput{Passphrase: strptr("admin12345")}); !errors.Is(err, domain.ErrPassphraseTaken) {
		t.Fatalf("expected ErrPassphraseTaken, got %v", err)
	}
	// 重置口令为新值
	if err := svc.Update(ctx, "u1", UpdateAccountInput{Passphrase: strptr("brand-new")}); err != nil {
		t.Fatalf("reset passphrase: %v", err)
	}
	svcAuth := NewAuthService(AuthServiceArgs{Users: us, Sessions: newFakeSessionStore()})
	if _, _, err := svcAuth.Login(ctx, "brand-new", LoginContext{}); err != nil {
		t.Fatalf("login with reset passphrase: %v", err)
	}
	// 非法名字
	if err := svc.Update(ctx, "u1", UpdateAccountInput{Name: strptr("")}); !errors.Is(err, domain.ErrInvalidName) {
		t.Fatalf("expected ErrInvalidName, got %v", err)
	}
}

func TestAccountService_LastAdminGuards(t *testing.T) {
	svc, us := newAccountServiceForTest()
	ctx := context.Background()
	us.seed(t, "a1", "唯一管理员", "admin12345", domain.RoleAdmin)
	us.seed(t, "u1", "老王", "user-secret", domain.RoleUser)

	// 删唯一 admin → 拒
	if err := svc.Delete(ctx, "a1"); !errors.Is(err, domain.ErrLastAdmin) {
		t.Fatalf("expected ErrLastAdmin on delete, got %v", err)
	}
	// 把唯一 admin 降级 → 拒
	if err := svc.Update(ctx, "a1", UpdateAccountInput{Role: roleptr(domain.RoleUser)}); !errors.Is(err, domain.ErrLastAdmin) {
		t.Fatalf("expected ErrLastAdmin on demote, got %v", err)
	}
	// 删 user → 可
	if err := svc.Delete(ctx, "u1"); err != nil {
		t.Fatalf("delete user: %v", err)
	}
	// 删不存在 → ErrUserNotFound
	if err := svc.Delete(ctx, "ghost"); !errors.Is(err, domain.ErrUserNotFound) {
		t.Fatalf("expected ErrUserNotFound, got %v", err)
	}
}
