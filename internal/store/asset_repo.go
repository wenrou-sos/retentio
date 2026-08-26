package store

import (
	"context"
	"database/sql"
	"strings"

	"retentio/internal/domain"
)

// AssetFilter 是资产列表查询的过滤条件。
type AssetFilter struct {
	Classification *domain.Classification
	Status         domain.AssetStatus
	Limit          int
	Offset         int
}

// CreateAsset 插入一条新的数据资产。
func (s *Store) CreateAsset(ctx context.Context, asset domain.DataAsset) error {
	tags, err := encodeTags(asset.Tags)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
INSERT INTO assets(id, name, classification, tags, owner, status, created_at, last_accessed_at, version)
VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		asset.ID, asset.Name, asset.Classification, tags, asset.Owner, asset.Status,
		encodeTime(asset.CreatedAt), encodeTime(asset.LastAccessedAt), asset.Version,
	)
	return translateConstraint(err, "创建资产失败", "资产标识已存在")
}

// GetAsset 按标识查询单个资产，未找到时返回领域未找到错误。
func (s *Store) GetAsset(ctx context.Context, id domain.AssetID) (domain.DataAsset, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, name, classification, tags, owner, status, created_at, last_accessed_at, version
FROM assets WHERE id = ?`, id)
	return scanAsset(row)
}

// ListAssets 分页查询资产，可按分类与状态过滤。
func (s *Store) ListAssets(ctx context.Context, filter AssetFilter) ([]domain.DataAsset, error) {
	limit := normalizeLimit(filter.Limit, 100, 500)
	offset := maxInt(filter.Offset, 0)
	query := `SELECT id, name, classification, tags, owner, status, created_at, last_accessed_at, version FROM assets`
	where, args := buildAssetWhere(filter)
	if where != "" {
		query += " WHERE " + where
	}
	query += " ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?"
	args = append(args, limit, offset)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, domain.NewInternalError("查询资产列表失败", err)
	}
	defer rows.Close()
	return scanAssets(rows)
}

// buildAssetWhere 根据过滤条件构造 WHERE 子句与参数。
func buildAssetWhere(filter AssetFilter) (string, []any) {
	clauses := make([]string, 0, 2)
	args := make([]any, 0, 2)
	if filter.Classification != nil {
		clauses = append(clauses, "classification = ?")
		args = append(args, *filter.Classification)
	}
	if filter.Status != "" {
		clauses = append(clauses, "status = ?")
		args = append(args, filter.Status)
	}
	return strings.Join(clauses, " AND "), args
}

// UpdateAsset 按乐观版本号更新资产，版本冲突时返回领域冲突错误。
func (s *Store) UpdateAsset(ctx context.Context, asset domain.DataAsset) error {
	tags, err := encodeTags(asset.Tags)
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `
UPDATE assets SET name = ?, classification = ?, tags = ?, owner = ?, status = ?,
    last_accessed_at = ?, version = version + 1
WHERE id = ? AND version = ?`,
		asset.Name, asset.Classification, tags, asset.Owner, asset.Status,
		encodeTime(asset.LastAccessedAt), asset.ID, asset.Version,
	)
	if err != nil {
		return domain.NewInternalError("更新资产失败", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return domain.NewInternalError("检查资产更新结果失败", err)
	}
	if count == 0 {
		return assetMissingOrConflict(ctx, s.db, "assets", string(asset.ID))
	}
	return nil
}

// scanAssets 扫描多行资产。
func scanAssets(rows *sql.Rows) ([]domain.DataAsset, error) {
	assets := make([]domain.DataAsset, 0)
	for rows.Next() {
		asset, err := scanAsset(rows)
		if err != nil {
			return nil, err
		}
		assets = append(assets, asset)
	}
	if err := rows.Err(); err != nil {
		return nil, domain.NewInternalError("遍历资产列表失败", err)
	}
	return assets, nil
}

// scanAsset 扫描单行资产。
func scanAsset(row scanner) (domain.DataAsset, error) {
	var asset domain.DataAsset
	var tags, createdAt, lastAccessedAt string
	if err := row.Scan(&asset.ID, &asset.Name, &asset.Classification, &tags, &asset.Owner,
		&asset.Status, &createdAt, &lastAccessedAt, &asset.Version); err != nil {
		if err == sql.ErrNoRows {
			return domain.DataAsset{}, domain.NewNotFoundError("资产不存在")
		}
		return domain.DataAsset{}, domain.NewInternalError("扫描资产失败", err)
	}
	var err error
	if asset.Tags, err = decodeTags(tags); err != nil {
		return domain.DataAsset{}, err
	}
	if asset.CreatedAt, err = parseTime(createdAt); err != nil {
		return domain.DataAsset{}, err
	}
	if asset.LastAccessedAt, err = parseTime(lastAccessedAt); err != nil {
		return domain.DataAsset{}, err
	}
	return asset, nil
}

// assetMissingOrConflict 判断更新未命中是因为记录不存在还是版本冲突。
func assetMissingOrConflict(ctx context.Context, db dbtx, table, id string) error {
	var exists int
	err := db.QueryRowContext(ctx, "SELECT COUNT(1) FROM "+table+" WHERE id = ?", id).Scan(&exists)
	if err != nil {
		return domain.NewInternalError("检查记录是否存在失败", err)
	}
	if exists == 0 {
		return domain.NewNotFoundError("资产不存在")
	}
	return domain.NewConflictError("资产已被并发修改，请重试")
}

// normalizeLimit 将限制归一化到 [1, maximum]，默认值使用 fallback。
func normalizeLimit(limit, fallback, maximum int) int {
	if limit <= 0 {
		limit = fallback
	}
	if limit > maximum {
		limit = maximum
	}
	return limit
}

// maxInt 返回两个整数中的较大者。
func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
