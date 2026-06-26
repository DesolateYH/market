package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"market-backend/internal/domain"
)

type UserRepository struct {
	db *sqlx.DB
}

func NewUserRepository(conn *sqlx.DB) *UserRepository {
	return &UserRepository{db: conn}
}

type userRow struct {
	ID           string `db:"id"`
	Name         string `db:"name"`
	PasswordHash string `db:"password_hash"`
	Role         string `db:"role"`
	CreatedAt    int64  `db:"created_at"`
	UpdatedAt    int64  `db:"updated_at"`
}

func rowToUser(r userRow) domain.User {
	return domain.User{
		ID:           r.ID,
		Name:         r.Name,
		PasswordHash: r.PasswordHash,
		Role:         domain.Role(r.Role).Normalized(),
		CreatedAt:    time.Unix(r.CreatedAt, 0).UTC(),
		UpdatedAt:    time.Unix(r.UpdatedAt, 0).UTC(),
	}
}

// Create 持久化账号。
func (r *UserRepository) Create(ctx context.Context, u domain.User) error {
	now := time.Now().Unix()
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO app_user (id, name, password_hash, role, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		u.ID, u.Name, u.PasswordHash, string(u.Role.Normalized()), now, now)
	if err != nil {
		return fmt.Errorf("user create: %w", err)
	}
	return nil
}

func (r *UserRepository) GetByID(ctx context.Context, id string) (domain.User, bool, error) {
	var row userRow
	err := r.db.GetContext(ctx, &row,
		`SELECT id, name, password_hash, role, created_at, updated_at FROM app_user WHERE id = ?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.User{}, false, nil
	}
	if err != nil {
		return domain.User{}, false, fmt.Errorf("user get by id: %w", err)
	}
	return rowToUser(row), true, nil
}

// ListAll 返回全部账号（含口令哈希，供登录遍历与唯一性校验）。
func (r *UserRepository) ListAll(ctx context.Context) ([]domain.User, error) {
	var rows []userRow
	err := r.db.SelectContext(ctx, &rows,
		`SELECT id, name, password_hash, role, created_at, updated_at FROM app_user ORDER BY created_at ASC`)
	if err != nil {
		return nil, fmt.Errorf("user list: %w", err)
	}
	users := make([]domain.User, 0, len(rows))
	for _, row := range rows {
		users = append(users, rowToUser(row))
	}
	return users, nil
}

func (r *UserRepository) UpdatePassword(ctx context.Context, id, passwordHash string) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE app_user SET password_hash = ?, updated_at = ? WHERE id = ?`,
		passwordHash, time.Now().Unix(), id)
	if err != nil {
		return fmt.Errorf("user update password: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrUserNotFound
	}
	return nil
}

// UpdateProfile 更新显示名与角色。
func (r *UserRepository) UpdateProfile(ctx context.Context, id, name string, role domain.Role) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE app_user SET name = ?, role = ?, updated_at = ? WHERE id = ?`,
		name, string(role.Normalized()), time.Now().Unix(), id)
	if err != nil {
		return fmt.Errorf("user update profile: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrUserNotFound
	}
	return nil
}

// Delete 在事务内级联删除账号名下所有业务数据、会话以及账号本身。
func (r *UserRepository) Delete(ctx context.Context, id string) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("user delete: begin: %w", err)
	}
	defer tx.Rollback()

	for _, tbl := range ownedTables {
		// 表名来自固定常量，非用户输入，拼接安全。
		if _, err := tx.ExecContext(ctx,
			fmt.Sprintf("DELETE FROM %s WHERE user_id = ?", tbl), id); err != nil {
			return fmt.Errorf("user delete %s: %w", tbl, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM session WHERE user_id = ?`, id); err != nil {
		return fmt.Errorf("user delete sessions: %w", err)
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM app_user WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("user delete row: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrUserNotFound
	}
	return tx.Commit()
}

func (r *UserRepository) CountAll(ctx context.Context) (int, error) {
	var n int
	if err := r.db.GetContext(ctx, &n, `SELECT COUNT(*) FROM app_user`); err != nil {
		return 0, fmt.Errorf("user count: %w", err)
	}
	return n, nil
}
