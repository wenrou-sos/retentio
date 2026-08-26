package store

import (
	"context"
	"database/sql"

	"retentio/internal/domain"
)

// HoldFilter 是法定保留列表查询的过滤条件。
type HoldFilter struct {
	Status domain.HoldStatus
	Limit  int
	Offset int
}

// CreateHold 插入一条新的法定保留。
func (s *Store) CreateHold(ctx context.Context, hold domain.LegalHold) error {
	tags, err := encodeTags(hold.Selector.Tags)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
INSERT INTO legal_holds(id, name, selector_classification, selector_tags, reason,
    status, placed_at, released_at)
VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		hold.ID, hold.Name, nullableClassification(hold.Selector.Classification), tags,
		hold.Reason, hold.Status, encodeTime(hold.PlacedAt), nullableTime(nil),
	)
	return translateConstraint(err, "创建法定保留失败", "法定保留标识已存在")
}

// GetHold 按标识查询单条法定保留。
func (s *Store) GetHold(ctx context.Context, id domain.HoldID) (domain.LegalHold, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, name, selector_classification, selector_tags, reason, status, placed_at, released_at
FROM legal_holds WHERE id = ?`, id)
	return scanHold(row)
}

// ListHolds 分页查询法定保留，可按状态过滤。
func (s *Store) ListHolds(ctx context.Context, filter HoldFilter) ([]domain.LegalHold, error) {
	limit := normalizeLimit(filter.Limit, 100, 500)
	offset := maxInt(filter.Offset, 0)
	query := `SELECT id, name, selector_classification, selector_tags, reason, status, placed_at, released_at FROM legal_holds`
	args := make([]any, 0, 3)
	if filter.Status != "" {
		query += " WHERE status = ?"
		args = append(args, filter.Status)
	}
	query += " ORDER BY placed_at DESC, id ASC LIMIT ? OFFSET ?"
	args = append(args, limit, offset)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, domain.NewInternalError("查询法定保留列表失败", err)
	}
	defer rows.Close()
	holds := make([]domain.LegalHold, 0)
	for rows.Next() {
		hold, err := scanHold(rows)
		if err != nil {
			return nil, err
		}
		holds = append(holds, hold)
	}
	if err := rows.Err(); err != nil {
		return nil, domain.NewInternalError("遍历法定保留列表失败", err)
	}
	return holds, nil
}

// UpdateHold 更新法定保留（用于释放操作，更新状态与释放时间）。
func (s *Store) UpdateHold(ctx context.Context, hold domain.LegalHold) error {
	var releasedAt any
	if !hold.ReleasedAt.IsZero() {
		releasedAt = encodeTime(hold.ReleasedAt)
	}
	result, err := s.db.ExecContext(ctx,
		`UPDATE legal_holds SET status = ?, released_at = ? WHERE id = ?`,
		hold.Status, releasedAt, hold.ID)
	if err != nil {
		return domain.NewInternalError("更新法定保留失败", err)
	}
	return checkAffected(result, "法定保留不存在")
}

// scanHold 扫描单行法定保留。
func scanHold(row scanner) (domain.LegalHold, error) {
	var hold domain.LegalHold
	var classification sql.NullString
	var tags string
	var placedAt string
	var releasedAt sql.NullString
	if err := row.Scan(&hold.ID, &hold.Name, &classification, &tags, &hold.Reason,
		&hold.Status, &placedAt, &releasedAt); err != nil {
		if err == sql.ErrNoRows {
			return domain.LegalHold{}, domain.NewNotFoundError("法定保留不存在")
		}
		return domain.LegalHold{}, domain.NewInternalError("扫描法定保留失败", err)
	}
	var err error
	if hold.Selector.Tags, err = decodeTags(tags); err != nil {
		return domain.LegalHold{}, err
	}
	if classification.Valid {
		parsed := domain.Classification(classification.String)
		hold.Selector.Classification = &parsed
	}
	if hold.PlacedAt, err = parseTime(placedAt); err != nil {
		return domain.LegalHold{}, err
	}
	released, err := parseNullableTime(releasedAt)
	if err != nil {
		return domain.LegalHold{}, err
	}
	if released != nil {
		hold.ReleasedAt = *released
	}
	return hold, nil
}
