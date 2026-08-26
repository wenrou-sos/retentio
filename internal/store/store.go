// Package store 提供基于 SQLite 的持久化实现，包含连接管理、数据库迁移
// 以及各领域实体的仓库。它只依赖 database/sql 与纯 Go 的 SQLite 驱动。
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"retentio/internal/domain"

	_ "modernc.org/sqlite"
)

// dbtx 抽象数据库连接与事务的公共查询能力，使仓库方法既可用于根连接，
// 也可用于事务内部。
type dbtx interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// Repository 是持久化层的端口，服务层仅依赖该接口，从而保持依赖方向向内。
type Repository interface {
	Ping(context.Context) error
	CreateAsset(context.Context, domain.DataAsset) error
	GetAsset(context.Context, domain.AssetID) (domain.DataAsset, error)
	ListAssets(context.Context, AssetFilter) ([]domain.DataAsset, error)
	UpdateAsset(context.Context, domain.DataAsset) error
	CreatePolicy(context.Context, domain.RetentionPolicy) error
	GetPolicy(context.Context, domain.PolicyID) (domain.RetentionPolicy, error)
	ListPolicies(context.Context, PolicyFilter) ([]domain.RetentionPolicy, error)
	UpdatePolicyStatus(context.Context, domain.PolicyID, domain.PolicyStatus) error
	CreateHold(context.Context, domain.LegalHold) error
	GetHold(context.Context, domain.HoldID) (domain.LegalHold, error)
	ListHolds(context.Context, HoldFilter) ([]domain.LegalHold, error)
	UpdateHold(context.Context, domain.LegalHold) error
	CreatePurgeJob(context.Context, domain.PurgeJob) error
	GetPurgeJob(context.Context, domain.PurgeJobID) (domain.PurgeJob, error)
	ListPurgeJobs(context.Context, PurgeJobFilter) ([]domain.PurgeJob, error)
	ListActivePurgeJobsForAsset(context.Context, domain.AssetID) ([]domain.PurgeJob, error)
	UpdatePurgeJob(context.Context, domain.PurgeJob) error
	AppendAudit(context.Context, domain.AuditEvent) error
	ListAudit(context.Context, AuditFilter) ([]domain.AuditEvent, error)
}

// Store 是 Repository 的具体实现。db 是当前查询目标（根连接或事务），
// root 始终指向真实连接池，用于开启事务与执行连接级操作。
type Store struct {
	db   dbtx
	root *sql.DB
}

// Open 打开（必要时创建）SQLite 数据库，启用 WAL 与忙等待，执行迁移并校验连通性。
func Open(ctx context.Context, path string) (*Store, error) {
	dsn := path
	if path == ":memory:" {
		dsn = "file:retentio-memory?mode=memory&cache=shared"
	} else if !strings.HasPrefix(path, "file:") {
		dsn = "file:" + path
	}
	dsn += delimiter(dsn) + "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("打开 SQLite 失败: %w", err)
	}
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(4)
	db.SetConnMaxIdleTime(5 * time.Minute)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("SQLite 连通性校验失败: %w", err)
	}
	if err := migrate(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Store{db: db, root: db}, nil
}

// delimiter 根据 DSN 是否已含查询参数，返回正确的连接符。
func delimiter(dsn string) string {
	if strings.Contains(dsn, "?") {
		return "&"
	}
	return "?"
}

// Close 关闭底层数据库连接。
func (s *Store) Close() error {
	if s.root == nil {
		return nil
	}
	return s.root.Close()
}

// Ping 校验数据库连通性，用于就绪探针。
func (s *Store) Ping(ctx context.Context) error {
	if s.root != nil {
		return s.root.PingContext(ctx)
	}
	var one int
	return s.db.QueryRowContext(ctx, "SELECT 1").Scan(&one)
}

// WithinTx 在事务内执行回调，回调收到的 Repository 绑定到该事务。
func (s *Store) WithinTx(ctx context.Context, fn func(Repository) error) error {
	if s.root == nil {
		return errors.New("不支持嵌套事务")
	}
	tx, err := s.root.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("开启事务失败: %w", err)
	}
	txStore := &Store{db: tx}
	if err := fn(txStore); err != nil {
		if rollbackErr := tx.Rollback(); rollbackErr != nil {
			return errors.Join(err, fmt.Errorf("回滚事务失败: %w", rollbackErr))
		}
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("提交事务失败: %w", err)
	}
	return nil
}

// translateConstraint 将唯一约束/主键冲突转换为领域冲突错误。
func translateConstraint(err error, code, message string) error {
	if err == nil {
		return nil
	}
	lower := strings.ToLower(err.Error())
	if strings.Contains(lower, "unique constraint") || strings.Contains(lower, "primary key") {
		return domain.NewConflictError(message)
	}
	return domain.NewInternalError(code, err)
}

// encodeTime 将时间编码为可排序的 UTC RFC3339 字符串。
func encodeTime(value time.Time) string {
	return value.UTC().Format(time.RFC3339Nano)
}

// parseTime 解析仓库中存储的时间字符串。
func parseTime(value string) (time.Time, error) {
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("解析存储时间 %q 失败: %w", value, err)
	}
	return parsed.UTC(), nil
}

// nullableTime 将可空时间指针转换为可写入 SQL 的值。
func nullableTime(value *time.Time) any {
	if value == nil {
		return nil
	}
	return encodeTime(*value)
}

// parseNullableTime 解析可空时间列。
func parseNullableTime(value sql.NullString) (*time.Time, error) {
	if !value.Valid {
		return nil, nil
	}
	parsed, err := parseTime(value.String)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}
