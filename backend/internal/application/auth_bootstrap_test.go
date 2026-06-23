package application

import (
	"context"
	"testing"

	"market-backend/internal/domain"
)

func TestEnsureAdmin_CreatesOnceIdempotently(t *testing.T) {
	svc, us, _ := newAuthServiceForTest()
	ctx := context.Background()

	id, err := svc.EnsureAdmin(ctx, AdminBootstrap{Username: "admin", Password: "adminpass1"})
	if err != nil {
		t.Fatalf("EnsureAdmin: %v", err)
	}
	if id != BootstrapAdminID {
		t.Fatalf("expected fixed admin id, got %q", id)
	}
	admin, found, _ := us.GetByID(ctx, BootstrapAdminID)
	if !found || admin.Role != domain.RoleAdmin || admin.Username != "admin" {
		t.Fatalf("admin not created correctly: %+v found=%v", admin, found)
	}

	// 再次调用应是空操作（仍只有 1 个用户）
	if _, err := svc.EnsureAdmin(ctx, AdminBootstrap{Username: "admin", Password: "adminpass1"}); err != nil {
		t.Fatalf("EnsureAdmin second call: %v", err)
	}
	if n, _ := us.CountAll(ctx); n != 1 {
		t.Fatalf("expected 1 user after idempotent ensure, got %d", n)
	}
}

func TestEnsureAdmin_GeneratesPasswordWhenEmpty(t *testing.T) {
	svc, _, _ := newAuthServiceForTest()
	ctx := context.Background()
	id, err := svc.EnsureAdmin(ctx, AdminBootstrap{Username: "admin", Password: ""})
	if err != nil {
		t.Fatalf("EnsureAdmin: %v", err)
	}
	if id != BootstrapAdminID {
		t.Fatalf("unexpected admin id %q", id)
	}
	// 空密码时随机生成，账号应存在（用错误密码登录得到 ErrInvalidCredentials 而非 unknown user）
	if _, _, err := svc.Login(ctx, "admin", "definitely-wrong"); err != domain.ErrInvalidCredentials {
		t.Fatalf("expected admin to exist with a real password, got %v", err)
	}
}
