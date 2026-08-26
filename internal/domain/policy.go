package domain

import (
	"fmt"
	"sort"
	"time"
)

// PolicyStatus 表示留存策略的启用状态。
type PolicyStatus string

const (
	PolicyStatusActive   PolicyStatus = "active"
	PolicyStatusDisabled PolicyStatus = "disabled"
)

// RetentionBasis 表示留存时长的起算基准。
type RetentionBasis string

const (
	BasisSinceCreation   RetentionBasis = "since_creation"
	BasisSinceLastAccess RetentionBasis = "since_last_access"
)

// IsValid 判断起算基准是否合法。
func (b RetentionBasis) IsValid() bool {
	return b == BasisSinceCreation || b == BasisSinceLastAccess
}

// Selector 是策略或法定保留的匹配条件。分类与标签之间是“与”关系，
// 标签集合内部是“或”关系；即资产需满足分类（若指定）且拥有任一指定标签（若指定）。
type Selector struct {
	Classification *Classification
	Tags           []string
}

// Validate 校验选择器至少包含分类或一个标签。
func (s Selector) Validate() error {
	if s.Classification == nil && len(s.Tags) == 0 {
		return NewValidationError("选择器必须至少包含分类或一个标签")
	}
	if s.Classification != nil && !s.Classification.IsValid() {
		return NewValidationError(fmt.Sprintf("选择器分类非法: %q", *s.Classification))
	}
	return nil
}

// Matches 判断资产是否满足选择器。
func (s Selector) Matches(classification Classification, tags []string) bool {
	if s.Classification != nil && *s.Classification != classification {
		return false
	}
	if len(s.Tags) == 0 {
		return true
	}
	for _, want := range s.Tags {
		for _, have := range tags {
			if want == have {
				return true
			}
		}
	}
	return false
}

// RetentionPolicy 定义一组数据资产的留存规则。
type RetentionPolicy struct {
	ID        PolicyID
	Name      string
	Selector  Selector
	Retention time.Duration
	Basis     RetentionBasis
	Priority  int
	Status    PolicyStatus
	Default   bool
}

// NewRetentionPolicy 创建一条 active 状态的留存策略并完成校验。
func NewRetentionPolicy(name string, selector Selector, retention time.Duration, basis RetentionBasis, priority int, isDefault bool) (*RetentionPolicy, error) {
	if err := validatePolicyFields(name, selector, retention, basis); err != nil {
		return nil, err
	}
	return &RetentionPolicy{
		ID:        NewPolicyID(),
		Name:      name,
		Selector:  normalizeSelector(selector),
		Retention: retention,
		Basis:     basis,
		Priority:  priority,
		Status:    PolicyStatusActive,
		Default:   isDefault,
	}, nil
}

// validatePolicyFields 集中校验策略字段。
func validatePolicyFields(name string, selector Selector, retention time.Duration, basis RetentionBasis) error {
	if name == "" {
		return NewValidationError("策略名称不能为空")
	}
	if err := selector.Validate(); err != nil {
		return err
	}
	if retention <= 0 {
		return NewValidationError("留存时长必须为正数")
	}
	if !basis.IsValid() {
		return NewValidationError(fmt.Sprintf("非法起算基准: %q", basis))
	}
	return nil
}

// normalizeSelector 规范化选择器标签并保留分类。
func normalizeSelector(selector Selector) Selector {
	return Selector{
		Classification: selector.Classification,
		Tags:           normalizeTags(selector.Tags),
	}
}

// IsActive 判断策略是否处于启用状态。
func (p *RetentionPolicy) IsActive() bool {
	return p.Status == PolicyStatusActive
}

// Disable 禁用策略。
func (p *RetentionPolicy) Disable() {
	p.Status = PolicyStatusDisabled
}

// Matches 判断资产是否匹配该策略。
func (p *RetentionPolicy) Matches(classification Classification, tags []string) bool {
	return p.Selector.Matches(classification, tags)
}

// Deadline 根据资产计算留存到期时间。起算基准决定以创建时间还是最后访问时间为起点。
func (p *RetentionPolicy) Deadline(asset *DataAsset) time.Time {
	if p.Basis == BasisSinceLastAccess {
		return asset.LastAccessedAt.Add(p.Retention)
	}
	return asset.CreatedAt.Add(p.Retention)
}

// ChoosePolicy 在候选策略中挑选生效策略：仅考虑 active 策略，
// 按优先级降序排列，优先级相同则按 ID 升序以保证确定性。
func ChoosePolicy(candidates []*RetentionPolicy) *RetentionPolicy {
	active := make([]*RetentionPolicy, 0, len(candidates))
	for _, candidate := range candidates {
		// 跳过空占位项：配置缓存并发刷新可能短暂留下 nil 槽位，
		// 不应因此中断整轮评估，其余有效策略照常参与选择。
		if candidate == nil {
			continue
		}
		if candidate.IsActive() {
			active = append(active, candidate)
		}
	}
	if len(active) == 0 {
		return nil
	}
	sort.SliceStable(active, func(i, j int) bool {
		if active[i].Priority != active[j].Priority {
			return active[i].Priority > active[j].Priority
		}
		return active[i].ID < active[j].ID
	})
	return active[0]
}
