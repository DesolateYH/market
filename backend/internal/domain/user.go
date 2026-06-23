package domain

import (
	"errors"
	"regexp"
	"strings"
	"time"
)

type Role string

const (
	RoleAdmin Role = "admin"
	RoleUser  Role = "user"
)

// Normalized 把未知角色归一为普通用户。
func (r Role) Normalized() Role {
	if r == RoleAdmin {
		return RoleAdmin
	}
	return RoleUser
}

type User struct {
	ID           string
	Username     string
	PasswordHash string
	Role         Role
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type Session struct {
	ID         string
	TokenHash  string
	UserID     string
	CreatedAt  time.Time
	ExpiresAt  time.Time
	LastSeenAt time.Time
}

var (
	ErrInvalidUsername    = errors.New("invalid username")
	ErrInvalidPassword    = errors.New("invalid password")
	ErrUsernameTaken      = errors.New("username already taken")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrSessionExpired     = errors.New("session expired")
	ErrSessionNotFound    = errors.New("session not found")
	ErrUserNotFound       = errors.New("user not found")
)

var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,32}$`)

// NormalizeUsername 去空白并小写，用于大小写不敏感唯一。
func NormalizeUsername(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

func ValidateUsername(raw string) error {
	if !usernamePattern.MatchString(strings.TrimSpace(raw)) {
		return ErrInvalidUsername
	}
	return nil
}

// ValidatePassword 要求 8..72 字节（72 为 bcrypt 输入上限）。
func ValidatePassword(pw string) error {
	if len(pw) < 8 || len(pw) > 72 {
		return ErrInvalidPassword
	}
	return nil
}
