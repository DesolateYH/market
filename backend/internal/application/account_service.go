package application

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"market-backend/internal/domain"
)

type AccountService struct {
	users UserStore
}

func NewAccountService(users UserStore) *AccountService {
	return &AccountService{users: users}
}

type CreateAccountInput struct {
	Name       string
	Role       domain.Role
	Passphrase string
}

type UpdateAccountInput struct {
	Name       *string
	Role       *domain.Role
	Passphrase *string
}

// List 返回全部账号，去除口令哈希。
func (s *AccountService) List(ctx context.Context) ([]domain.User, error) {
	accounts, err := s.users.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	for i := range accounts {
		accounts[i].PasswordHash = ""
	}
	return accounts, nil
}

// Exists 报告账号是否存在，供只按路径 id 操作的管理端接口先行校验。
func (s *AccountService) Exists(ctx context.Context, id string) (bool, error) {
	_, ok, err := s.users.GetByID(ctx, id)
	return ok, err
}

// Create 新建账号（user 或 admin）。
func (s *AccountService) Create(ctx context.Context, in CreateAccountInput) (domain.User, error) {
	if err := domain.ValidateName(in.Name); err != nil {
		return domain.User{}, err
	}
	if err := domain.ValidatePassphrase(in.Passphrase); err != nil {
		return domain.User{}, err
	}
	accounts, err := s.users.ListAll(ctx)
	if err != nil {
		return domain.User{}, err
	}
	if passphraseTaken(accounts, in.Passphrase, "") {
		return domain.User{}, domain.ErrPassphraseTaken
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Passphrase), bcrypt.DefaultCost)
	if err != nil {
		return domain.User{}, fmt.Errorf("account: hash passphrase: %w", err)
	}
	acc := domain.User{
		ID:           uuid.NewString(),
		Name:         in.Name,
		PasswordHash: string(hash),
		Role:         in.Role.Normalized(),
	}
	if err := s.users.Create(ctx, acc); err != nil {
		return domain.User{}, err
	}
	acc.PasswordHash = ""
	return acc, nil
}

// Update 改名/改角色/重置口令（任一可选）。
func (s *AccountService) Update(ctx context.Context, id string, in UpdateAccountInput) error {
	target, found, err := s.users.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if !found {
		return domain.ErrUserNotFound
	}
	accounts, err := s.users.ListAll(ctx)
	if err != nil {
		return err
	}

	// 角色/名字：UpdateProfile 一次写入，需算出目标值。
	name := target.Name
	role := target.Role
	if in.Name != nil {
		if err := domain.ValidateName(*in.Name); err != nil {
			return err
		}
		name = *in.Name
	}
	if in.Role != nil {
		role = in.Role.Normalized()
		// 把最后一个 admin 降级为 user → 拒。
		if target.Role == domain.RoleAdmin && role != domain.RoleAdmin && countAdmins(accounts) <= 1 {
			return domain.ErrLastAdmin
		}
	}
	if in.Name != nil || in.Role != nil {
		if err := s.users.UpdateProfile(ctx, id, name, role); err != nil {
			return err
		}
	}

	if in.Passphrase != nil {
		if err := domain.ValidatePassphrase(*in.Passphrase); err != nil {
			return err
		}
		if passphraseTaken(accounts, *in.Passphrase, id) {
			return domain.ErrPassphraseTaken
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(*in.Passphrase), bcrypt.DefaultCost)
		if err != nil {
			return fmt.Errorf("account: hash passphrase: %w", err)
		}
		if err := s.users.UpdatePassword(ctx, id, string(hash)); err != nil {
			return err
		}
	}
	return nil
}

// Delete 删除账号及名下数据；不得删除最后一个 admin。
func (s *AccountService) Delete(ctx context.Context, id string) error {
	target, found, err := s.users.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if !found {
		return domain.ErrUserNotFound
	}
	accounts, err := s.users.ListAll(ctx)
	if err != nil {
		return err
	}
	if target.Role == domain.RoleAdmin && countAdmins(accounts) <= 1 {
		return domain.ErrLastAdmin
	}
	return s.users.Delete(ctx, id)
}

func countAdmins(accounts []domain.User) int {
	n := 0
	for _, a := range accounts {
		if a.Role.Normalized() == domain.RoleAdmin {
			n++
		}
	}
	return n
}
