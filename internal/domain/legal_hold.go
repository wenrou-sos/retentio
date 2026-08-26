package domain

import "time"

// HoldStatus 表示法定保留的状态。
type HoldStatus string

const (
	HoldStatusActive   HoldStatus = "active"
	HoldStatusReleased HoldStatus = "released"
)

// LegalHold 是对清除行为的强制阻断。它不改变资产的留存策略，
// 而是覆盖到期判断，使匹配资产进入 retained 状态。
type LegalHold struct {
	ID         HoldID
	Name       string
	Selector   Selector
	Reason     string
	Status     HoldStatus
	PlacedAt   time.Time
	ReleasedAt time.Time
}

// NewLegalHold 创建一条 active 状态的法定保留。
func NewLegalHold(name string, selector Selector, reason string, now time.Time) (*LegalHold, error) {
	if name == "" {
		return nil, NewValidationError("法定保留名称不能为空")
	}
	if err := selector.Validate(); err != nil {
		return nil, err
	}
	if reason == "" {
		return nil, NewValidationError("法定保留必须提供理由")
	}
	return &LegalHold{
		ID:       NewHoldID(),
		Name:     name,
		Selector: normalizeSelector(selector),
		Reason:   reason,
		Status:   HoldStatusActive,
		PlacedAt: now,
	}, nil
}

// IsActive 判断法定保留是否仍处于生效状态。
func (h *LegalHold) IsActive() bool {
	return h.Status == HoldStatusActive
}

// Release 释放法定保留。
func (h *LegalHold) Release(at time.Time) {
	h.Status = HoldStatusReleased
	h.ReleasedAt = at
}

// Matches 判断资产是否匹配该法定保留。
func (h *LegalHold) Matches(classification Classification, tags []string) bool {
	return h.Selector.Matches(classification, tags)
}

// IsHeld 判断资产是否被给定的一组法定保留所保护。
func IsHeld(holds []*LegalHold, classification Classification, tags []string) bool {
	for _, hold := range holds {
		// 跳过空占位项：配置缓存并发刷新可能短暂留下 nil 槽位，
		// 不应因此中断整轮评估，其余有效法定保留照常参与保护判定。
		if hold == nil {
			continue
		}
		if hold.IsActive() && hold.Matches(classification, tags) {
			return true
		}
	}
	return false
}
