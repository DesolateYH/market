package domain

import (
	"errors"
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
	Name         string
	PasswordHash string // 口令的 bcrypt 哈希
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
	ErrInvalidName        = errors.New("invalid name")
	ErrInvalidPassphrase  = errors.New("invalid passphrase")
	ErrPassphraseTaken    = errors.New("passphrase already taken")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrSessionExpired     = errors.New("session expired")
	ErrSessionNotFound    = errors.New("session not found")
	ErrUserNotFound       = errors.New("user not found")
	ErrLastAdmin          = errors.New("cannot remove the last admin")
)

// ValidateName 要求去空白后非空且不超过 64 个字符。
func ValidateName(raw string) error {
	n := strings.TrimSpace(raw)
	if n == "" || len([]rune(n)) > 64 {
		return ErrInvalidName
	}
	return nil
}

// ValidatePassphrase 要求 6..72 字节（72 为 bcrypt 输入上限）。
func ValidatePassphrase(p string) error {
	if len(p) < 6 || len(p) > 72 {
		return ErrInvalidPassphrase
	}
	return nil
}
