package store

import (
	"context"
	"database/sql"

	"retentio/internal/domain"
)

// PurgeJobFilter 是清除任务列表查询的过滤条件。
type PurgeJobFilter struct {
	Status  domain.PurgeJobStatus
	AssetID domain.AssetID
	Limit   int
	Offset  int
}

// CreatePurgeJob 插入一条新的清除任务，幂等键冲突时返回领域冲突错误。
func (s *Store) CreatePurgeJob(ctx context.Context, job domain.PurgeJob) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO purge_jobs(id, asset_id, policy_id, due_at, status, attempts, max_attempts,
    next_attempt_at, last_error, idempotency_key, created_at, updated_at)
VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		job.ID, job.AssetID, job.PolicyID, encodeTime(job.DueAt), job.Status, job.Attempts,
		job.MaxAttempts, encodeTime(job.NextAttemptAt), job.LastError, job.IdempotencyKey,
		encodeTime(job.CreatedAt), encodeTime(job.UpdatedAt),
	)
	return translateConstraint(err, "创建清除任务失败", "清除任务已存在（幂等键重复）")
}

// GetPurgeJob 按标识查询单条清除任务。
func (s *Store) GetPurgeJob(ctx context.Context, id domain.PurgeJobID) (domain.PurgeJob, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, asset_id, policy_id, due_at, status, attempts, max_attempts,
       next_attempt_at, last_error, idempotency_key, created_at, updated_at
FROM purge_jobs WHERE id = ?`, id)
	return scanPurgeJob(row)
}

// ListPurgeJobs 分页查询清除任务，可按状态与资产过滤。
func (s *Store) ListPurgeJobs(ctx context.Context, filter PurgeJobFilter) ([]domain.PurgeJob, error) {
	limit := normalizeLimit(filter.Limit, 100, 500)
	offset := maxInt(filter.Offset, 0)
	query := `SELECT id, asset_id, policy_id, due_at, status, attempts, max_attempts, next_attempt_at, last_error, idempotency_key, created_at, updated_at FROM purge_jobs`
	args := make([]any, 0, 4)
	where := ""
	if filter.Status != "" {
		where = "status = ?"
		args = append(args, filter.Status)
	}
	if filter.AssetID != "" {
		if where != "" {
			where += " AND "
		}
		where += "asset_id = ?"
		args = append(args, filter.AssetID)
	}
	if where != "" {
		query += " WHERE " + where
	}
	query += " ORDER BY created_at ASC, id ASC LIMIT ? OFFSET ?"
	args = append(args, limit, offset)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, domain.NewInternalError("查询清除任务列表失败", err)
	}
	defer rows.Close()
	jobs := make([]domain.PurgeJob, 0)
	for rows.Next() {
		job, err := scanPurgeJob(rows)
		if err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	if err := rows.Err(); err != nil {
		return nil, domain.NewInternalError("遍历清除任务列表失败", err)
	}
	return jobs, nil
}

// ListActivePurgeJobsForAsset 查询指定资产的所有未完结清除任务。
func (s *Store) ListActivePurgeJobsForAsset(ctx context.Context, assetID domain.AssetID) ([]domain.PurgeJob, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, asset_id, policy_id, due_at, status, attempts, max_attempts,
       next_attempt_at, last_error, idempotency_key, created_at, updated_at
FROM purge_jobs WHERE asset_id = ? AND status IN ('pending', 'scheduled', 'running')
ORDER BY created_at ASC, id ASC`, assetID)
	if err != nil {
		return nil, domain.NewInternalError("查询资产清除任务失败", err)
	}
	defer rows.Close()
	jobs := make([]domain.PurgeJob, 0)
	for rows.Next() {
		job, err := scanPurgeJob(rows)
		if err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	if err := rows.Err(); err != nil {
		return nil, domain.NewInternalError("遍历资产清除任务失败", err)
	}
	return jobs, nil
}

// UpdatePurgeJob 全量更新清除任务的可变字段。
func (s *Store) UpdatePurgeJob(ctx context.Context, job domain.PurgeJob) error {
	result, err := s.db.ExecContext(ctx, `
UPDATE purge_jobs SET status = ?, attempts = ?, max_attempts = ?, next_attempt_at = ?,
    last_error = ?, updated_at = ? WHERE id = ?`,
		job.Status, job.Attempts, job.MaxAttempts, encodeTime(job.NextAttemptAt),
		job.LastError, encodeTime(job.UpdatedAt), job.ID,
	)
	if err != nil {
		return domain.NewInternalError("更新清除任务失败", err)
	}
	return checkAffected(result, "清除任务不存在")
}

// scanPurgeJob 扫描单行清除任务。
func scanPurgeJob(row scanner) (domain.PurgeJob, error) {
	var job domain.PurgeJob
	var dueAt, nextAttemptAt, createdAt, updatedAt string
	if err := row.Scan(&job.ID, &job.AssetID, &job.PolicyID, &dueAt, &job.Status,
		&job.Attempts, &job.MaxAttempts, &nextAttemptAt, &job.LastError,
		&job.IdempotencyKey, &createdAt, &updatedAt); err != nil {
		if err == sql.ErrNoRows {
			return domain.PurgeJob{}, domain.NewNotFoundError("清除任务不存在")
		}
		return domain.PurgeJob{}, domain.NewInternalError("扫描清除任务失败", err)
	}
	var err error
	if job.DueAt, err = parseTime(dueAt); err != nil {
		return domain.PurgeJob{}, err
	}
	if job.NextAttemptAt, err = parseTime(nextAttemptAt); err != nil {
		return domain.PurgeJob{}, err
	}
	if job.CreatedAt, err = parseTime(createdAt); err != nil {
		return domain.PurgeJob{}, err
	}
	if job.UpdatedAt, err = parseTime(updatedAt); err != nil {
		return domain.PurgeJob{}, err
	}
	return job, nil
}
