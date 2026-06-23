package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"market-backend/internal/domain"
)

// --- 内存假 store ---

type fakeUserStore struct {
	byID       map[string]domain.User
	byUsername map[string]domain.User
}

func newFakeUserStore() *fakeUserStore {
	return &fakeUserStore{byID: map[string]domain.User{}, byUsername: map[string]domain.User{}}
}

func (f *fakeUserStore) Create(_ context.Context, u domain.User) error {
	key := domain.NormalizeUsername(u.Username)
	if _, ok := f.byUsername[key]; ok {
		return domain.ErrUsernameTaken
	}
	u.Username = key
	u.CreatedAt = time.Now()
	u.UpdatedAt = u.CreatedAt
	f.byID[u.ID] = u
	f.byUsername[key] = u
	return nil
}
func (f *fakeUserStore) GetByID(_ context.Context, id string) (domain.User, bool, error) {
	u, ok := f.byID[id]
	return u, ok, nil
}
func (f *fakeUserStore) GetByUsername(_ context.Context, username string) (domain.User, bool, error) {
	u, ok := f.byUsername[domain.NormalizeUsername(username)]
	return u, ok, nil
}
func (f *fakeUserStore) UpdatePassword(_ context.Context, id, hash string) error {
	u, ok := f.byID[id]
	if !ok {
		return domain.ErrUserNotFound
	}
	u.PasswordHash = hash
	f.byID[id] = u
	f.byUsername[u.Username] = u
	return nil
}
func (f *fakeUserStore) CountAll(_ context.Context) (int, error) { return len(f.byID), nil }

type fakeSessionStore struct {
	byHash map[string]domain.Session
	byID   map[string]domain.Session
}

func newFakeSessionStore() *fakeSessionStore {
	return &fakeSessionStore{byHash: map[string]domain.Session{}, byID: map[string]domain.Session{}}
}
func (f *fakeSessionStore) Create(_ context.Context, s domain.Session) error {
	f.byHash[s.TokenHash] = s
	f.byID[s.ID] = s
	return nil
}
func (f *fakeSessionStore) GetByTokenHash(_ context.Context, h string) (domain.Session, bool, error) {
	s, ok := f.byHash[h]
	return s, ok, nil
}
func (f *fakeSessionStore) Touch(_ context.Context, id string, lastSeen, expiresAt time.Time) error {
	s := f.byID[id]
	s.LastSeenAt = lastSeen
	s.ExpiresAt = expiresAt
	f.byID[id] = s
	f.byHash[s.TokenHash] = s
	return nil
}
func (f *fakeSessionStore) Delete(_ context.Context, h string) error {
	s, ok := f.byHash[h]
	if ok {
		delete(f.byHash, h)
		delete(f.byID, s.ID)
	}
	return nil
}

func newAuthServiceForTest() (*AuthService, *fakeUserStore, *fakeSessionStore) {
	us := newFakeUserStore()
	ss := newFakeSessionStore()
	return NewAuthService(AuthServiceArgs{Users: us, Sessions: ss}), us, ss
}

// --- 测试 ---

func TestAuthService_RegisterThenLogin(t *testing.T) {
	svc, us, _ := newAuthServiceForTest()
	ctx := context.Background()

	user, token, err := svc.Register(ctx, "Alice", "password123")
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if user.Username != "alice" || user.Role != domain.RoleUser {
		t.Fatalf("unexpected user: %+v", user)
	}
	if token == "" {
		t.Fatal("expected non-empty token")
	}
	// 返回的 user 不应泄漏哈希；校验存储侧确实做了哈希（非明文、非空）。
	if user.PasswordHash != "" {
		t.Fatalf("returned user must not leak password hash, got %q", user.PasswordHash)
	}
	stored, _, _ := us.GetByID(ctx, user.ID)
	if stored.PasswordHash == "" || stored.PasswordHash == "password123" {
		t.Fatalf("stored password should be hashed, got %q", stored.PasswordHash)
	}

	authed, err := svc.Authenticate(ctx, token)
	if err != nil {
		t.Fatalf("Authenticate after register: %v", err)
	}
	if authed.ID != user.ID {
		t.Fatalf("authenticate mismatch: %+v", authed)
	}

	_, token2, err := svc.Login(ctx, "alice", "password123")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if token2 == "" || token2 == token {
		t.Fatalf("expected a fresh token on login")
	}
}

func TestAuthService_RegisterValidation(t *testing.T) {
	svc, _, _ := newAuthServiceForTest()
	ctx := context.Background()
	if _, _, err := svc.Register(ctx, "ab", "password123"); !errors.Is(err, domain.ErrInvalidUsername) {
		t.Fatalf("expected ErrInvalidUsername, got %v", err)
	}
	if _, _, err := svc.Register(ctx, "alice", "short"); !errors.Is(err, domain.ErrInvalidPassword) {
		t.Fatalf("expected ErrInvalidPassword, got %v", err)
	}
	_, _, _ = svc.Register(ctx, "alice", "password123")
	if _, _, err := svc.Register(ctx, "ALICE", "password123"); !errors.Is(err, domain.ErrUsernameTaken) {
		t.Fatalf("expected ErrUsernameTaken, got %v", err)
	}
}

func TestAuthService_LoginWrongPassword(t *testing.T) {
	svc, _, _ := newAuthServiceForTest()
	ctx := context.Background()
	_, _, _ = svc.Register(ctx, "alice", "password123")
	if _, _, err := svc.Login(ctx, "alice", "wrongpass"); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials for bad password, got %v", err)
	}
	if _, _, err := svc.Login(ctx, "ghost", "password123"); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials for unknown user, got %v", err)
	}
}

func TestAuthService_AuthenticateExpired(t *testing.T) {
	svc, us, ss := newAuthServiceForTest()
	ctx := context.Background()
	_ = us.Create(ctx, domain.User{ID: "u1", Username: "alice", PasswordHash: "h", Role: domain.RoleUser})
	// 直接塞一个过期会话；token 原文是 "rawtoken"
	raw := "rawtoken"
	_ = ss.Create(ctx, domain.Session{
		ID: "s1", TokenHash: HashToken(raw), UserID: "u1",
		CreatedAt:  time.Now().Add(-48 * time.Hour),
		ExpiresAt:  time.Now().Add(-time.Hour),
		LastSeenAt: time.Now().Add(-48 * time.Hour),
	})
	if _, err := svc.Authenticate(ctx, raw); !errors.Is(err, domain.ErrSessionExpired) {
		t.Fatalf("expected ErrSessionExpired, got %v", err)
	}
}

func TestAuthService_LogoutAndChangePassword(t *testing.T) {
	svc, _, _ := newAuthServiceForTest()
	ctx := context.Background()
	user, token, _ := svc.Register(ctx, "alice", "password123")

	if err := svc.Logout(ctx, token); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if _, err := svc.Authenticate(ctx, token); !errors.Is(err, domain.ErrSessionNotFound) {
		t.Fatalf("expected ErrSessionNotFound after logout, got %v", err)
	}

	if err := svc.ChangePassword(ctx, user.ID, "password123", "newpassword1"); err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	if _, _, err := svc.Login(ctx, "alice", "newpassword1"); err != nil {
		t.Fatalf("login with new password: %v", err)
	}
	if err := svc.ChangePassword(ctx, user.ID, "wrongold", "anotherone1"); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials for wrong old password, got %v", err)
	}
}
