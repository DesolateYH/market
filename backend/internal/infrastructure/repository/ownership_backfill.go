package repository

import (
	"context"
	"fmt"

	"github.com/jmoiron/sqlx"
)

// ownedTables 是需要按用户归属的顶层业务表。
var ownedTables = []string{
	"portfolio",
	"watchlist",
	"analysis_run",
	"scheduled_job",
	"alert_rule",
	"alert_event",
	"notification",
	"report_template",
	"recommendation_run",
}

// BackfillOwnership 把所有无主（user_id 为空字符串）的业务行指派给 adminID。
// 仅影响 user_id 为空字符串的行，故幂等。
//
// 注意：app_setting 的作用域重分类（ai/smtp/ocr → __global__、source_config → adminID）
// 推迟到 Plan 2，与 app_setting 复合主键重建一并进行。
func BackfillOwnership(ctx context.Context, db *sqlx.DB, adminID string) error {
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("backfill: begin: %w", err)
	}
	defer tx.Rollback()

	for _, tbl := range ownedTables {
		// 表名来自固定常量，非用户输入，拼接安全。
		if _, err := tx.ExecContext(ctx,
			fmt.Sprintf("UPDATE %s SET user_id = ? WHERE user_id = ''", tbl), adminID); err != nil {
			return fmt.Errorf("backfill %s: %w", tbl, err)
		}
	}

	return tx.Commit()
}
