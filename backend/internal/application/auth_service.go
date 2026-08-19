package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"market-backend/internal/domain"
)

const (
	// BootstrapAdminID 是预置管理员的固定 ID，便于幂等初始化与回填。
	BootstrapAdminID = "00000000-0000-0000-0000-000000000001"

	sessionTTL           = 30 * 24 * time.Hour
	sessionTouchInterval = time.Hour
)

type UserStore interface {
	Create(ctx context.Context, u domain.User) error
	GetByID(ctx context.Context, id string) (domain.User, bool, error)
	ListAll(ctx context.Context) ([]domain.User, error)
	UpdatePassword(ctx context.Context, id, passwordHash string) error
	UpdateProfile(ctx context.Context, id, name string, role domain.Role) error
	Delete(ctx context.Context, id string) error
	CountAll(ctx context.Context) (int, error)
}

type SessionStore interface {
	Create(ctx context.Context, s domain.Session) error
	GetByTokenHash(ctx context.Context, tokenHash string) (domain.Session, bool, error)
	Touch(ctx context.Context, id string, lastSeen, expiresAt time.Time) error
	Delete(ctx context.Context, tokenHash string) error
}

// LoginContext 携带 HTTP 层提取的请求元数据，供审计记录使用。
type LoginContext struct {
	IP        string
	UserAgent string
}

// LoginEventSink 旁路接收登录审计事件（由 repository.LoginEventRepository 实现）。
type LoginEventSink interface {
	Append(ctx context.Context, e domain.LoginEvent) error
}

type AuthService struct {
	users    UserStore
	sessions SessionStore
	events   LoginEventSink
	flags    FlagStore
}

type AuthServiceArgs struct {
	Users    UserStore
	Sessions SessionStore
	Events   LoginEventSink // 可选；nil 表示不记录
	// Flags 可选：给了才会在管理员改口令后立刻撤下「仍在用默认口令」的提示，
	// 否则要等下次启动重新检测。
	Flags FlagStore
}

func NewAuthService(args AuthServiceArgs) *AuthService {
	return &AuthService{users: args.Users, sessions: args.Sessions, events: args.Events, flags: args.Flags}
}

// recordEvent 旁路写入登录审计事件；写入失败仅记日志、不阻断主流程。
func (s *AuthService) recordEvent(ctx context.Context, userID string, t domain.LoginEventType, meta LoginContext) {
	if s.events == nil {
		return
	}
	e := domain.LoginEvent{
		ID:        uuid.NewString(),
		UserID:    userID,
		EventType: t,
		IP:        meta.IP,
		UserAgent: meta.UserAgent,
		CreatedAt: time.Now(),
	}
	if err := s.events.Append(ctx, e); err != nil {
		log.Printf("auth: record login event %s: %v", t, err)
	}
}

// HashToken 返回会话 token 原文的 sha-256 十六进制串（库里只存这个）。
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("auth: token rand: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// passphraseTaken 判断给定口令是否已被某账号占用（excludeID 跳过自身）。
func passphraseTaken(accounts []domain.User, passphrase, excludeID string) bool {
	for _, a := range accounts {
		if a.ID == excludeID {
			continue
		}
		if bcrypt.CompareHashAndPassword([]byte(a.PasswordHash), []byte(passphrase)) == nil {
			return true
		}
	}
	return false
}

func (s *AuthService) issueSession(ctx context.Context, userID string) (string, error) {
	raw, err := newToken()
	if err != nil {
		return "", err
	}
	now := time.Now()
	sess := domain.Session{
		ID:         uuid.NewString(),
		TokenHash:  HashToken(raw),
		UserID:     userID,
		CreatedAt:  now,
		ExpiresAt:  now.Add(sessionTTL),
		LastSeenAt: now,
	}
	if err := s.sessions.Create(ctx, sess); err != nil {
		return "", err
	}
	return raw, nil
}

// Login 遍历账号比对口令，命中则签发会话。口令即身份。
func (s *AuthService) Login(ctx context.Context, passphrase string, meta LoginContext) (domain.User, string, error) {
	accounts, err := s.users.ListAll(ctx)
	if err != nil {
		return domain.User{}, "", err
	}
	for _, a := range accounts {
		if bcrypt.CompareHashAndPassword([]byte(a.PasswordHash), []byte(passphrase)) == nil {
			token, err := s.issueSession(ctx, a.ID)
			if err != nil {
				return domain.User{}, "", err
			}
			s.recordEvent(ctx, a.ID, domain.LoginSuccess, meta)
			a.PasswordHash = ""
			return a, token, nil
		}
	}
	s.recordEvent(ctx, "", domain.LoginFailure, meta)
	return domain.User{}, "", domain.ErrInvalidCredentials
}

// Authenticate 用 token 原文换取用户；过期返回 ErrSessionExpired，未知返回 ErrSessionNotFound。
func (s *AuthService) Authenticate(ctx context.Context, rawToken string) (domain.User, error) {
	if rawToken == "" {
		return domain.User{}, domain.ErrSessionNotFound
	}
	hash := HashToken(rawToken)
	sess, found, err := s.sessions.GetByTokenHash(ctx, hash)
	if err != nil {
		return domain.User{}, err
	}
	if !found {
		return domain.User{}, domain.ErrSessionNotFound
	}
	now := time.Now()
	if now.After(sess.ExpiresAt) {
		_ = s.sessions.Delete(ctx, hash)
		return domain.User{}, domain.ErrSessionExpired
	}
	// 写入节流：超过间隔才滑动续期
	if now.Sub(sess.LastSeenAt) > sessionTouchInterval {
		_ = s.sessions.Touch(ctx, sess.ID, now, now.Add(sessionTTL))
	}
	user, found, err := s.users.GetByID(ctx, sess.UserID)
	if err != nil {
		return domain.User{}, err
	}
	if !found {
		return domain.User{}, domain.ErrSessionNotFound
	}
	user.PasswordHash = ""
	return user, nil
}

func (s *AuthService) Logout(ctx context.Context, rawToken string, meta LoginContext) error {
	hash := HashToken(rawToken)
	if sess, found, err := s.sessions.GetByTokenHash(ctx, hash); err == nil && found {
		s.recordEvent(ctx, sess.UserID, domain.Logout, meta)
	}
	return s.sessions.Delete(ctx, hash)
}

// ChangePassphrase 校验旧口令后设新口令；新口令需通过校验且全局唯一。
func (s *AuthService) ChangePassphrase(ctx context.Context, userID, oldPassphrase, newPassphrase string) error {
	user, found, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	if !found {
		return domain.ErrUserNotFound
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(oldPassphrase)) != nil {
		return domain.ErrInvalidCredentials
	}
	if err := domain.ValidatePassphrase(newPassphrase); err != nil {
		return err
	}
	accounts, err := s.users.ListAll(ctx)
	if err != nil {
		return err
	}
	if passphraseTaken(accounts, newPassphrase, userID) {
		return domain.ErrPassphraseTaken
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassphrase), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("auth: hash passphrase: %w", err)
	}
	if err := s.users.UpdatePassword(ctx, userID, string(hash)); err != nil {
		return err
	}
	// Best-effort: the warning is a nudge, and failing the password change because
	// a flag write failed would be the worse outcome. The next boot re-derives it.
	if s.flags != nil {
		if err := ClearDefaultPassphraseFlag(ctx, s.flags, userID); err != nil {
			log.Printf("auth: clear default-passphrase flag: %v", err)
		}
	}
	return nil
}
