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
	GetByUsername(ctx context.Context, username string) (domain.User, bool, error)
	UpdatePassword(ctx context.Context, id, passwordHash string) error
	CountAll(ctx context.Context) (int, error)
}

type SessionStore interface {
	Create(ctx context.Context, s domain.Session) error
	GetByTokenHash(ctx context.Context, tokenHash string) (domain.Session, bool, error)
	Touch(ctx context.Context, id string, lastSeen, expiresAt time.Time) error
	Delete(ctx context.Context, tokenHash string) error
}

type AuthService struct {
	users    UserStore
	sessions SessionStore
}

type AuthServiceArgs struct {
	Users    UserStore
	Sessions SessionStore
}

func NewAuthService(args AuthServiceArgs) *AuthService {
	return &AuthService{users: args.Users, sessions: args.Sessions}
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

func bootstrapLog(format string, args ...any) {
	log.Printf("[bootstrap] "+format, args...)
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

// Register 创建普通用户并自动登录，返回用户与会话 token 原文。
func (s *AuthService) Register(ctx context.Context, username, password string) (domain.User, string, error) {
	if err := domain.ValidateUsername(username); err != nil {
		return domain.User{}, "", err
	}
	if err := domain.ValidatePassword(password); err != nil {
		return domain.User{}, "", err
	}
	if _, found, err := s.users.GetByUsername(ctx, username); err != nil {
		return domain.User{}, "", err
	} else if found {
		return domain.User{}, "", domain.ErrUsernameTaken
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return domain.User{}, "", fmt.Errorf("auth: hash password: %w", err)
	}
	user := domain.User{
		ID:           uuid.NewString(),
		Username:     domain.NormalizeUsername(username),
		PasswordHash: string(hash),
		Role:         domain.RoleUser,
	}
	if err := s.users.Create(ctx, user); err != nil {
		return domain.User{}, "", err
	}
	token, err := s.issueSession(ctx, user.ID)
	if err != nil {
		return domain.User{}, "", err
	}
	user.PasswordHash = "" // 不向上层泄漏哈希
	return user, token, nil
}

// Login 校验凭据并签发新会话。
func (s *AuthService) Login(ctx context.Context, username, password string) (domain.User, string, error) {
	user, found, err := s.users.GetByUsername(ctx, username)
	if err != nil {
		return domain.User{}, "", err
	}
	if !found {
		return domain.User{}, "", domain.ErrInvalidCredentials
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return domain.User{}, "", domain.ErrInvalidCredentials
	}
	token, err := s.issueSession(ctx, user.ID)
	if err != nil {
		return domain.User{}, "", err
	}
	user.PasswordHash = ""
	return user, token, nil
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

func (s *AuthService) Logout(ctx context.Context, rawToken string) error {
	return s.sessions.Delete(ctx, HashToken(rawToken))
}

func (s *AuthService) ChangePassword(ctx context.Context, userID, oldPassword, newPassword string) error {
	user, found, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	if !found {
		return domain.ErrUserNotFound
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(oldPassword)) != nil {
		return domain.ErrInvalidCredentials
	}
	if err := domain.ValidatePassword(newPassword); err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("auth: hash password: %w", err)
	}
	return s.users.UpdatePassword(ctx, userID, string(hash))
}

// AdminBootstrap 配置预置管理员的初始凭据。
type AdminBootstrap struct {
	Username string
	Password string
}

// EnsureAdmin 幂等地保证固定 ID 的管理员存在，返回其 ID。
// Password 为空时随机生成并在日志打印一次（提示尽快修改）。
func (s *AuthService) EnsureAdmin(ctx context.Context, cfg AdminBootstrap) (string, error) {
	if _, found, err := s.users.GetByID(ctx, BootstrapAdminID); err != nil {
		return "", err
	} else if found {
		return BootstrapAdminID, nil
	}

	username := domain.NormalizeUsername(cfg.Username)
	if username == "" {
		username = "admin"
	}
	password := cfg.Password
	if password == "" {
		raw, err := newToken()
		if err != nil {
			return "", err
		}
		password = raw[:16]
		bootstrapLog("generated admin password: %s (set ADMIN_PASSWORD to override; please change after first login)", password)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("auth: hash admin password: %w", err)
	}
	admin := domain.User{
		ID:           BootstrapAdminID,
		Username:     username,
		PasswordHash: string(hash),
		Role:         domain.RoleAdmin,
	}
	if err := s.users.Create(ctx, admin); err != nil {
		return "", err
	}
	return BootstrapAdminID, nil
}
