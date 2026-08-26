package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// migration 是单个幂等迁移步骤。
type migration struct {
	version int
	up      string
}

// migrations 是全部迁移，按版本升序执行。已发布的版本不得修改，
// 只允许追加新版本，以保证既有数据库可重复升级。
var migrations = []migration{
	{
		version: 1,
		up: `
CREATE TABLE IF NOT EXISTS assets (
	id                TEXT PRIMARY KEY,
	name              TEXT NOT NULL,
	classification    TEXT NOT NULL,
	tags              TEXT NOT NULL,
	owner             TEXT NOT NULL,
	status            TEXT NOT NULL,
	created_at        TEXT NOT NULL,
	last_accessed_at  TEXT NOT NULL,
	version           INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS retention_policies (
	id                      TEXT PRIMARY KEY,
	name                    TEXT NOT NULL,
	selector_classification TEXT,
	selector_tags           TEXT NOT NULL,
	retention_ns            INTEGER NOT NULL,
	basis                   TEXT NOT NULL,
	priority                INTEGER NOT NULL,
	status                  TEXT NOT NULL,
	is_default              INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS legal_holds (
	id                      TEXT PRIMARY KEY,
	name                    TEXT NOT NULL,
	selector_classification TEXT,
	selector_tags           TEXT NOT NULL,
	reason                  TEXT NOT NULL,
	status                  TEXT NOT NULL,
	placed_at               TEXT NOT NULL,
	released_at             TEXT
);
CREATE TABLE IF NOT EXISTS purge_jobs (
	id               TEXT PRIMARY KEY,
	asset_id         TEXT NOT NULL,
	policy_id        TEXT NOT NULL,
	due_at           TEXT NOT NULL,
	status           TEXT NOT NULL,
	attempts         INTEGER NOT NULL,
	max_attempts     INTEGER NOT NULL,
	next_attempt_at  TEXT NOT NULL,
	last_error       TEXT NOT NULL DEFAULT '',
	idempotency_key  TEXT NOT NULL UNIQUE,
	created_at       TEXT NOT NULL,
	updated_at       TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS audit_events (
	id          TEXT PRIMARY KEY,
	action      TEXT NOT NULL,
	subject     TEXT NOT NULL,
	target_type TEXT NOT NULL,
	target_id   TEXT NOT NULL,
	details     TEXT NOT NULL,
	at          TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS schema_migrations (
	version    INTEGER PRIMARY KEY,
	applied_at TEXT NOT NULL
);
`,
	},
	{
		version: 2,
		up:      `CREATE INDEX IF NOT EXISTS idx_purge_jobs_status ON purge_jobs(status, next_attempt_at);`,
	},
	{
		version: 3,
		up:      `CREATE INDEX IF NOT EXISTS idx_assets_status ON assets(status);`,
	},
}

// migrate 以事务方式依次应用未执行的迁移，并记录版本号。
func migrate(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		applied_at TEXT NOT NULL
	)`); err != nil {
		return fmt.Errorf("初始化迁移表失败: %w", err)
	}
	for _, step := range migrations {
		if err := applyMigration(ctx, db, step); err != nil {
			return err
		}
	}
	return nil
}

// applyMigration 检查版本是否已应用，未应用则在事务内执行并记录。
func applyMigration(ctx context.Context, db *sql.DB, step migration) error {
	var exists int
	err := db.QueryRowContext(ctx, `SELECT COUNT(1) FROM schema_migrations WHERE version = ?`, step.version).Scan(&exists)
	if err != nil {
		return fmt.Errorf("查询迁移版本失败: %w", err)
	}
	if exists > 0 {
		return nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("开启迁移事务失败: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, step.up); err != nil {
		return fmt.Errorf("执行迁移 %d 失败: %w", step.version, err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations(version, applied_at) VALUES (?, ?)`,
		step.version, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		return fmt.Errorf("记录迁移版本失败: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("提交迁移事务失败: %w", err)
	}
	return nil
}
