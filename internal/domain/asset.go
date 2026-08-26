package domain

import (
	"fmt"
	"sort"
	"time"
)

// AssetStatus 表示数据资产的业务状态。
type AssetStatus string

const (
	AssetStatusActive        AssetStatus = "active"
	AssetStatusRetained      AssetStatus = "retained"
	AssetStatusPurgeApproved AssetStatus = "purge_approved"
	AssetStatusPurged        AssetStatus = "purged"
)

// validAssetStatuses 是所有合法资产状态的集合。
var validAssetStatuses = map[AssetStatus]bool{
	AssetStatusActive:        true,
	AssetStatusRetained:      true,
	AssetStatusPurgeApproved: true,
	AssetStatusPurged:        true,
}

// IsValid 判断资产状态是否合法。
func (s AssetStatus) IsValid() bool {
	return validAssetStatuses[s]
}

// DataAsset 是留存治理的核心实体，描述一件需要按生命周期管理的数据。
type DataAsset struct {
	ID             AssetID
	Name           string
	Classification Classification
	Tags           []string
	Owner          string
	Status         AssetStatus
	CreatedAt      time.Time
	LastAccessedAt time.Time
	Version        int64
}

// NewDataAsset 创建一个处于 active 状态的新资产，并完成字段校验。
// 标签会被去重并排序，保证选择器匹配的确定性。
func NewDataAsset(name string, classification Classification, tags []string, owner string, now time.Time) (*DataAsset, error) {
	if err := validateAssetFields(name, classification, tags, owner); err != nil {
		return nil, err
	}
	return &DataAsset{
		ID:             NewAssetID(),
		Name:           name,
		Classification: classification,
		Tags:           normalizeTags(tags),
		Owner:          owner,
		Status:         AssetStatusActive,
		CreatedAt:      now,
		LastAccessedAt: now,
		Version:        1,
	}, nil
}

// validateAssetFields 集中校验资产的新增与修改字段。
func validateAssetFields(name string, classification Classification, tags []string, owner string) error {
	if name == "" {
		return NewValidationError("资产名称不能为空")
	}
	if !classification.IsValid() {
		return NewValidationError(fmt.Sprintf("非法数据分类: %q", classification))
	}
	if owner == "" {
		return NewValidationError("资产所有者不能为空")
	}
	for _, tag := range tags {
		if tag == "" {
			return NewValidationError("资产标签不能为空字符串")
		}
	}
	return nil
}

// normalizeTags 去除空白、去重并排序标签。
func normalizeTags(tags []string) []string {
	seen := make(map[string]bool)
	normalized := make([]string, 0, len(tags))
	for _, tag := range tags {
		trimmed := trimSpace(tag)
		if trimmed == "" || seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		normalized = append(normalized, trimmed)
	}
	sort.Strings(normalized)
	return normalized
}

// trimSpace 是 strings.TrimSpace 的薄封装，集中放置便于阅读。
func trimSpace(s string) string {
	// 手动去除首尾空白，避免引入额外的包依赖。
	start, end := 0, len(s)
	for start < end && isSpace(s[start]) {
		start++
	}
	for end > start && isSpace(s[end-1]) {
		end--
	}
	return s[start:end]
}

// isSpace 判断字节是否为常见空白字符。
func isSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

// MarkRetained 将资产置于法定保留状态。仅允许 active 或 purge_approved 资产进入保留态。
func (a *DataAsset) MarkRetained() error {
	if a.Status == AssetStatusPurged {
		return NewForbiddenError("已清除的资产无法再置为保留")
	}
	a.Status = AssetStatusRetained
	return nil
}

// MarkActive 将资产恢复为活跃状态，允许从 retained 或 purge_approved 迁移回来。
// 当法定保留释放后不再到期，或策略变更导致资产不再符合清除条件时使用。
func (a *DataAsset) MarkActive() error {
	if a.Status == AssetStatusPurged {
		return NewForbiddenError("已清除的资产无法恢复为活跃")
	}
	a.Status = AssetStatusActive
	return nil
}

// MarkPurgeApproved 将资产标记为到期可清除。仅允许 active 或 retained 资产进入。
func (a *DataAsset) MarkPurgeApproved() error {
	if a.Status == AssetStatusPurged {
		return NewForbiddenError("已清除的资产无法再批准清除")
	}
	a.Status = AssetStatusPurgeApproved
	return nil
}

// MarkPurged 将资产置为已清除终态。仅允许 purge_approved 资产被清除。
func (a *DataAsset) MarkPurged() error {
	if a.Status != AssetStatusPurgeApproved {
		return NewConflictError(fmt.Sprintf("只有处于 purge_approved 的资产才能清除，当前为 %s", a.Status))
	}
	a.Status = AssetStatusPurged
	return nil
}

// IsPurged 判断资产是否已清除。
func (a *DataAsset) IsPurged() bool {
	return a.Status == AssetStatusPurged
}

// BumpVersion 递增乐观并发版本号。
func (a *DataAsset) BumpVersion() {
	a.Version++
}

// Update 更新资产的可变字段，并递增版本号。更新会触发状态合法性校验。
func (a *DataAsset) Update(name string, classification Classification, tags []string, owner string) error {
	if err := validateAssetFields(name, classification, tags, owner); err != nil {
		return err
	}
	if a.IsPurged() {
		return NewForbiddenError("已清除的资产不可修改")
	}
	a.Name = name
	a.Classification = classification
	a.Tags = normalizeTags(tags)
	a.Owner = owner
	a.BumpVersion()
	return nil
}

// TouchLastAccessed 更新资产的最后访问时间。
func (a *DataAsset) TouchLastAccessed(at time.Time) {
	a.LastAccessedAt = at
}
