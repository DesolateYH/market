package application

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"golang.org/x/crypto/bcrypt"

	"market-backend/internal/domain"
)

// FlagStore 是引导用的一次性标记存储（由 SettingsRepository 实现）。
type FlagStore interface {
	Get(ctx context.Context, key string) (json.RawMessage, bool, error)
	Set(ctx context.Context, key string, value json.RawMessage) error
}

const passphraseBootstrapFlag = "passphrase_bootstrap"

func bootstrapLog(format string, args ...any) {
	log.Printf("[bootstrap] "+format, args...)
}

// EnsurePassphraseAdmin 保证存在可登录的管理员：
//   - 空库：新建固定 ID 的管理员，口令为 defaultPassphrase。
//   - 非空库且未做过迁移：把遗留管理员（固定 ID）的口令一次性置为 defaultPassphrase，
//     补全空 name，然后写下标记，之后不再覆盖（admin 可自行改口令）。
//
// 返回管理员 ID（始终为 BootstrapAdminID）。
func EnsurePassphraseAdmin(ctx context.Context, users UserStore, flags FlagStore, defaultPassphrase string) (string, error) {
	n, err := users.CountAll(ctx)
	if err != nil {
		return "", err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(defaultPassphrase), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("bootstrap: hash passphrase: %w", err)
	}

	if n == 0 {
		admin := domain.User{
			ID:           BootstrapAdminID,
			Name:         "管理员",
			PasswordHash: string(hash),
			Role:         domain.RoleAdmin,
		}
		if err := users.Create(ctx, admin); err != nil {
			return "", err
		}
		bootstrapLog("created admin account with default passphrase %q (please change after first login)", defaultPassphrase)
		return BootstrapAdminID, nil
	}

	// 非空库：仅当标记未置时，一次性重置遗留管理员口令。
	if _, done, err := flags.Get(ctx, passphraseBootstrapFlag); err != nil {
		return "", err
	} else if !done {
		if admin, found, err := users.GetByID(ctx, BootstrapAdminID); err != nil {
			return "", err
		} else if found {
			name := admin.Name
			if name == "" {
				name = "管理员"
			}
			if err := users.UpdateProfile(ctx, BootstrapAdminID, name, domain.RoleAdmin); err != nil {
				return "", err
			}
			if err := users.UpdatePassword(ctx, BootstrapAdminID, string(hash)); err != nil {
				return "", err
			}
			bootstrapLog("reset legacy admin passphrase to default %q (one-time; change after login)", defaultPassphrase)
		}
		if err := flags.Set(ctx, passphraseBootstrapFlag, json.RawMessage(`{"done":true}`)); err != nil {
			return "", err
		}
	}
	return BootstrapAdminID, nil
}
