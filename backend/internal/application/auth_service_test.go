package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"market-backend/internal/domain"

	"golang.org/x/crypto/bcrypt"
)

// --- 内存假 store ---

type fakeUserStore struct {
	byID map[string]domain.User
	seq  int
}

func newFakeUserStore() *fakeUserStore {
	return &fakeUserStore{byID: map[string]domain.User{}}
}

func (f *fakeUserStore) Create(_ context.Context, u domain.User) error {
	f.seq++
	u.CreatedAt = time.Unix(int64(f.seq), 0)
	u.UpdatedAt = u.CreatedAt
	f.byID[u.ID] = u
	return nil
}
func (f *fakeUserStore) GetByID(_ context.Context, id string) (domain.User, bool, error) {
	u, ok := f.byID[id]
	return u, ok, nil
}
func (f *fakeUserStore) ListAll(_ context.Context) ([]domain.User, error) {
	out := make([]domain.User, 0, len(f.byID))
	for _, u := range f.byID {
		out = append(out, u)
	}
	return out, nil
}
func (f *fakeUserStore) UpdatePassword(_ context.Context, id, hash string) error {
	u, ok := f.byID[id]
	if !ok {
		return domain.ErrUserNotFound
	}
	u.PasswordHash = hash
	f.byID[id] = u
	return nil
}
func (f *fakeUserStore) UpdateProfile(_ context.Context, id, name string, role domain.Role) error {
	u, ok := f.byID[id]
	if !ok {
		return domain.ErrUserNotFound
	}
	u.Name = name
	u.Role = role.Normalized()
	f.byID[id] = u
	return nil
}
func (f *fakeUserStore) Delete(_ context.Context, id string) error {
	if _, ok := f.byID[id]; !ok {
		return domain.ErrUserNotFound
	}
	delete(f.byID, id)
	return nil
}
func (f *fakeUserStore) CountAll(_ context.Context) (int, error) { return len(f.byID), nil }

// 测试辅助：直接塞一个带哈希口令的账号。
func (f *fakeUserStore) seed(t *testing.T, id, name, passphrase string, role domain.Role) {
	t.Helper()
	h, err := bcrypt.GenerateFromPassword([]byte(passphrase), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	_ = f.Create(context.Background(), domain.User{ID: id, Name: name, PasswordHash: string(h), Role: role})
}

type fakeSessionStore struct {
	byHash  map[string]domain.Session
	byID    map[string]domain.Session
	touches int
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
	f.touches++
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

type fakeEventSink struct {
	events []domain.LoginEvent
	err    error
}

func (f *fakeEventSink) Append(_ context.Context, e domain.LoginEvent) error {
	if f.err != nil {
		return f.err
	}
	f.events = append(f.events, e)
	return nil
}

func newAuthServiceWithSink() (*AuthService, *fakeUserStore, *fakeEventSink) {
	us := newFakeUserStore()
	ss := newFakeSessionStore()
	sink := &fakeEventSink{}
	svc := NewAuthService(AuthServiceArgs{Users: us, Sessions: ss, Events: sink})
	return svc, us, sink
}

var errSinkBoom = errors.New("sink boom")

// --- 测试 ---

func TestAuthService_RecordsLoginEvents(t *testing.T) {
	svc, us, sink := newAuthServiceWithSink()
	ctx := context.Background()
	us.seed(t, "u-1", "alice", "correct-horse", domain.RoleUser)

	// 成功
	_, token, err := svc.Login(ctx, "correct-horse", LoginContext{IP: "1.1.1.1", UserAgent: "ua"})
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	// 失败
	if _, _, err := svc.Login(ctx, "wrong", LoginContext{IP: "2.2.2.2"}); err == nil {
		t.Fatal("expected login failure")
	}
	// 登出
	if err := svc.Logout(ctx, token, LoginContext{IP: "1.1.1.1"}); err != nil {
		t.Fatalf("logout: %v", err)
	}

	if len(sink.events) != 3 {
		t.Fatalf("got %d events, want 3", len(sink.events))
	}
	if sink.events[0].EventType != domain.LoginSuccess || sink.events[0].UserID != "u-1" || sink.events[0].IP != "1.1.1.1" {
		t.Fatalf("success event wrong: %+v", sink.events[0])
	}
	if sink.events[1].EventType != domain.LoginFailure || sink.events[1].UserID != "" {
		t.Fatalf("failure event wrong: %+v", sink.events[1])
	}
	if sink.events[2].EventType != domain.Logout || sink.events[2].UserID != "u-1" {
		t.Fatalf("logout event wrong: %+v", sink.events[2])
	}
}

func TestAuthService_EventSinkFailureDoesNotBlockLogin(t *testing.T) {
	us := newFakeUserStore()
	ss := newFakeSessionStore()
	sink := &fakeEventSink{err: errSinkBoom}
	svc := NewAuthService(AuthServiceArgs{Users: us, Sessions: ss, Events: sink})
	us.seed(t, "u-1", "alice", "correct-horse", domain.RoleUser)

	if _, _, err := svc.Login(context.Background(), "correct-horse", LoginContext{}); err != nil {
		t.Fatalf("login must succeed despite sink failure, got %v", err)
	}
}

func TestAuthService_LoginByPassphrase(t *testing.T) {
	svc, us, _ := newAuthServiceForTest()
	ctx := context.Background()
	us.seed(t, "admin1", "管理员", "admin12345", domain.RoleAdmin)
	us.seed(t, "user1", "老王", "user-secret", domain.RoleUser)

	// 命中 admin
	u, token, err := svc.Login(ctx, "admin12345", LoginContext{})
	if err != nil {
		t.Fatalf("Login admin: %v", err)
	}
	if u.ID != "admin1" || u.Role != domain.RoleAdmin {
		t.Fatalf("wrong account matched: %+v", u)
	}
	if token == "" || u.PasswordHash != "" {
		t.Fatalf("token empty or hash leaked: token=%q hash=%q", token, u.PasswordHash)
	}
	// 命中 user
	u2, _, err := svc.Login(ctx, "user-secret", LoginContext{})
	if err != nil || u2.ID != "user1" {
		t.Fatalf("Login user: %+v err=%v", u2, err)
	}
	// 错误口令
	if _, _, err := svc.Login(ctx, "nope-nope", LoginContext{}); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}
}

func TestAuthService_AuthenticateExpired(t *testing.T) {
	svc, us, ss := newAuthServiceForTest()
	ctx := context.Background()
	us.seed(t, "u1", "甲", "secret-xx", domain.RoleUser)
	raw := "rawtoken"
	_ = ss.Create(ctx, domain.Session{
		ID: "s1", TokenHash: HashToken(raw), UserID: "u1",
		CreatedAt: time.Now().Add(-48 * time.Hour), ExpiresAt: time.Now().Add(-time.Hour), LastSeenAt: time.Now().Add(-48 * time.Hour),
	})
	if _, err := svc.Authenticate(ctx, raw); !errors.Is(err, domain.ErrSessionExpired) {
		t.Fatalf("expected ErrSessionExpired, got %v", err)
	}
}

func TestAuthService_AuthenticateSlidesExpiryOnlyPastTheThrottle(t *testing.T) {
	svc, us, ss := newAuthServiceForTest()
	ctx := context.Background()
	us.seed(t, "u1", "甲", "secret-xx", domain.RoleUser)
	now := time.Now()

	// Seen a minute ago: renewing on every request would write on each call.
	fresh := "tok-fresh"
	_ = ss.Create(ctx, domain.Session{
		ID: "s-fresh", TokenHash: HashToken(fresh), UserID: "u1",
		CreatedAt: now.Add(-time.Hour), ExpiresAt: now.Add(sessionTTL), LastSeenAt: now.Add(-time.Minute),
	})
	if _, err := svc.Authenticate(ctx, fresh); err != nil {
		t.Fatalf("Authenticate fresh: %v", err)
	}
	if ss.touches != 0 {
		t.Fatalf("expected no write for a recently-seen session, got %d", ss.touches)
	}

	// Seen two hours ago: past the throttle, so the session slides forward.
	stale := "tok-stale"
	oldExpiry := now.Add(time.Hour)
	_ = ss.Create(ctx, domain.Session{
		ID: "s-stale", TokenHash: HashToken(stale), UserID: "u1",
		CreatedAt: now.Add(-48 * time.Hour), ExpiresAt: oldExpiry, LastSeenAt: now.Add(-2 * time.Hour),
	})
	user, err := svc.Authenticate(ctx, stale)
	if err != nil {
		t.Fatalf("Authenticate stale: %v", err)
	}
	if ss.touches != 1 {
		t.Fatalf("expected exactly one renewal write, got %d", ss.touches)
	}
	if got := ss.byID["s-stale"].ExpiresAt; !got.After(oldExpiry) {
		t.Fatalf("expiry not extended: %v", got)
	}
	if user.PasswordHash != "" {
		t.Fatalf("password hash leaked from Authenticate")
	}
}

func TestAuthService_AuthenticateRejectsEmptyTokenAndOrphanSession(t *testing.T) {
	svc, us, ss := newAuthServiceForTest()
	ctx := context.Background()
	us.seed(t, "u1", "甲", "secret-xx", domain.RoleUser)

	if _, err := svc.Authenticate(ctx, ""); !errors.Is(err, domain.ErrSessionNotFound) {
		t.Fatalf("expected ErrSessionNotFound for an empty token, got %v", err)
	}

	// A live session whose account was deleted must not authenticate.
	raw := "tok-orphan"
	now := time.Now()
	_ = ss.Create(ctx, domain.Session{
		ID: "s1", TokenHash: HashToken(raw), UserID: "u1",
		CreatedAt: now, ExpiresAt: now.Add(sessionTTL), LastSeenAt: now,
	})
	_ = us.Delete(ctx, "u1")
	if _, err := svc.Authenticate(ctx, raw); !errors.Is(err, domain.ErrSessionNotFound) {
		t.Fatalf("expected ErrSessionNotFound for a deleted account, got %v", err)
	}
}

func TestAuthService_AuthenticateDropsTheExpiredSessionRow(t *testing.T) {
	svc, us, ss := newAuthServiceForTest()
	ctx := context.Background()
	us.seed(t, "u1", "甲", "secret-xx", domain.RoleUser)
	raw := "tok-expired"
	_ = ss.Create(ctx, domain.Session{
		ID: "s1", TokenHash: HashToken(raw), UserID: "u1",
		CreatedAt: time.Now().Add(-48 * time.Hour), ExpiresAt: time.Now().Add(-time.Hour), LastSeenAt: time.Now().Add(-48 * time.Hour),
	})
	if _, err := svc.Authenticate(ctx, raw); !errors.Is(err, domain.ErrSessionExpired) {
		t.Fatalf("expected ErrSessionExpired, got %v", err)
	}
	if _, found, _ := ss.GetByTokenHash(ctx, HashToken(raw)); found {
		t.Fatal("expected the expired session to be deleted")
	}
}

func TestAuthService_LogoutAndChangePassphrase(t *testing.T) {
	svc, us, _ := newAuthServiceForTest()
	ctx := context.Background()
	us.seed(t, "u1", "甲", "old-secret", domain.RoleUser)
	us.seed(t, "u2", "乙", "other-secret", domain.RoleUser)

	_, token, _ := svc.Login(ctx, "old-secret", LoginContext{})
	if err := svc.Logout(ctx, token, LoginContext{}); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if _, err := svc.Authenticate(ctx, token); !errors.Is(err, domain.ErrSessionNotFound) {
		t.Fatalf("expected ErrSessionNotFound after logout, got %v", err)
	}

	if err := svc.ChangePassphrase(ctx, "u1", "old-secret", "new-secret"); err != nil {
		t.Fatalf("ChangePassphrase: %v", err)
	}
	if _, _, err := svc.Login(ctx, "new-secret", LoginContext{}); err != nil {
		t.Fatalf("login with new passphrase: %v", err)
	}
	// 旧口令错误
	if err := svc.ChangePassphrase(ctx, "u1", "wrong-old", "another-secret"); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}
	// 新口令太短
	if err := svc.ChangePassphrase(ctx, "u1", "new-secret", "123"); !errors.Is(err, domain.ErrInvalidPassphrase) {
		t.Fatalf("expected ErrInvalidPassphrase, got %v", err)
	}
	// 新口令撞了 u2 的口令
	if err := svc.ChangePassphrase(ctx, "u1", "new-secret", "other-secret"); !errors.Is(err, domain.ErrPassphraseTaken) {
		t.Fatalf("expected ErrPassphraseTaken, got %v", err)
	}
}
