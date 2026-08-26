package store

import (
	"context"
	"database/sql"
	"time"

	"retentio/internal/domain"
)

// PolicyFilter 是策略列表查询的过滤条件。
type PolicyFilter struct {
	Status domain.PolicyStatus
	Limit  int
	Offset int
}

// CreatePolicy 插入一条新的留存策略。
func (s *Store) CreatePolicy(ctx context.Context, policy domain.RetentionPolicy) error {
	tags, err := encodeTags(policy.Selector.Tags)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
INSERT INTO retention_policies(id, name, selector_classification, selector_tags,
    retention_ns, basis, priority, status, is_default)
VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		policy.ID, policy.Name, nullableClassification(policy.Selector.Classification), tags,
		policy.Retention.Nanoseconds(), policy.Basis, policy.Priority, policy.Status,
		boolToInt(policy.Default),
	)
	return translateConstraint(err, "创建策略失败", "策略标识已存在")
}

// GetPolicy 按标识查询单条策略。
func (s *Store) GetPolicy(ctx context.Context, id domain.PolicyID) (domain.RetentionPolicy, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, name, selector_classification, selector_tags, retention_ns, basis,
       priority, status, is_default
FROM retention_policies WHERE id = ?`, id)
	return scanPolicy(row)
}

// ListPolicies 分页查询策略，可按状态过滤。
func (s *Store) ListPolicies(ctx context.Context, filter PolicyFilter) ([]domain.RetentionPolicy, error) {
	limit := normalizeLimit(filter.Limit, 100, 500)
	offset := maxInt(filter.Offset, 0)
	query := `SELECT id, name, selector_classification, selector_tags, retention_ns, basis, priority, status, is_default FROM retention_policies`
	args := make([]any, 0, 3)
	if filter.Status != "" {
		query += " WHERE status = ?"
		args = append(args, filter.Status)
	}
	query += " ORDER BY priority DESC, id ASC LIMIT ? OFFSET ?"
	args = append(args, limit, offset)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, domain.NewInternalError("查询策略列表失败", err)
	}
	defer rows.Close()
	policies := make([]domain.RetentionPolicy, 0)
	for rows.Next() {
		policy, err := scanPolicy(rows)
		if err != nil {
			return nil, err
		}
		policies = append(policies, policy)
	}
	if err := rows.Err(); err != nil {
		return nil, domain.NewInternalError("遍历策略列表失败", err)
	}
	return policies, nil
}

// UpdatePolicyStatus 更新策略状态，用于禁用或重新启用。
func (s *Store) UpdatePolicyStatus(ctx context.Context, id domain.PolicyID, status domain.PolicyStatus) error {
	result, err := s.db.ExecContext(ctx,
		`UPDATE retention_policies SET status = ? WHERE id = ?`, status, id)
	if err != nil {
		return domain.NewInternalError("更新策略状态失败", err)
	}
	return checkAffected(result, "策略不存在")
}

// scanPolicy 扫描单行策略。
func scanPolicy(row scanner) (domain.RetentionPolicy, error) {
	var policy domain.RetentionPolicy
	var classification sql.NullString
	var tags string
	var retentionNs int64
	var isDefault int
	if err := row.Scan(&policy.ID, &policy.Name, &classification, &tags, &retentionNs,
		&policy.Basis, &policy.Priority, &policy.Status, &isDefault); err != nil {
		if err == sql.ErrNoRows {
			return domain.RetentionPolicy{}, domain.NewNotFoundError("策略不存在")
		}
		return domain.RetentionPolicy{}, domain.NewInternalError("扫描策略失败", err)
	}
	var err error
	if policy.Selector.Tags, err = decodeTags(tags); err != nil {
		return domain.RetentionPolicy{}, err
	}
	if classification.Valid {
		parsed := domain.Classification(classification.String)
		policy.Selector.Classification = &parsed
	}
	policy.Retention = time.Duration(retentionNs)
	policy.Default = isDefault != 0
	return policy, nil
}

// nullableClassification 将可空分类指针转换为可写入 SQL 的值。
func nullableClassification(value *domain.Classification) any {
	if value == nil {
		return nil
	}
	return string(*value)
}

// boolToInt 将布尔值转换为 0/1 整数。
func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

// checkAffected 校验更新是否影响至少一行，否则返回未找到错误。
func checkAffected(result sql.Result, notFoundMessage string) error {
	count, err := result.RowsAffected()
	if err != nil {
		return domain.NewInternalError("检查更新结果失败", err)
	}
	if count == 0 {
		return domain.NewNotFoundError(notFoundMessage)
	}
	return nil
}
