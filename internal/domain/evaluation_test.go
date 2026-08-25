package domain

import (
	"testing"
	"time"
)

func TestEvaluateRetentionOutcomes(t *testing.T) {
	now := time.Date(2026, 8, 25, 0, 0, 0, 0, time.UTC)
	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	recent := now.Add(-time.Hour)

	asset := &DataAsset{
		ID:             AssetID("ast_1"),
		Classification: ClassificationInternal,
		CreatedAt:      old,
		LastAccessedAt: recent,
	}
	selector := Selector{Classification: classificationPtr(ClassificationInternal)}
	policy, _ := NewRetentionPolicy("内部数据", selector, 90*24*time.Hour, BasisSinceCreation, 1, false)

	// 无策略
	decision := EvaluateRetention(asset, nil, nil, now)
	if decision.Outcome != OutcomeNoPolicy {
		t.Fatalf("无策略时应为 no_policy，实际 %s", decision.Outcome)
	}

	// 未到期：自最后访问起算 90 天
	accessPolicy, _ := NewRetentionPolicy("自访问", selector, 90*24*time.Hour, BasisSinceLastAccess, 1, false)
	decision = EvaluateRetention(asset, []*RetentionPolicy{accessPolicy}, nil, now)
	if decision.Outcome != OutcomeNotDue {
		t.Fatalf("未到期时应为 not_due，实际 %s", decision.Outcome)
	}

	// 已到期
	decision = EvaluateRetention(asset, []*RetentionPolicy{policy}, nil, now)
	if decision.Outcome != OutcomeDue {
		t.Fatalf("已到期时应为 due，实际 %s", decision.Outcome)
	}

	// 法定保留
	hold, _ := NewLegalHold("调查保留", selector, "合规调查", now)
	decision = EvaluateRetention(asset, []*RetentionPolicy{policy}, []*LegalHold{hold}, now)
	if decision.Outcome != OutcomeHeld {
		t.Fatalf("有法定保留时应为 held，实际 %s", decision.Outcome)
	}
}

func TestEvaluateRetentionIdempotencyKeyStable(t *testing.T) {
	now := time.Date(2026, 8, 25, 0, 0, 0, 0, time.UTC)
	asset := &DataAsset{
		ID:             AssetID("ast_1"),
		Classification: ClassificationInternal,
		CreatedAt:      now.Add(-365 * 24 * time.Hour),
	}
	selector := Selector{Classification: classificationPtr(ClassificationInternal)}
	policy, _ := NewRetentionPolicy("策略", selector, 30*24*time.Hour, BasisSinceCreation, 1, false)

	first := EvaluateRetention(asset, []*RetentionPolicy{policy}, nil, now)
	second := EvaluateRetention(asset, []*RetentionPolicy{policy}, nil, now.Add(time.Hour))
	if first.IdempotencyKey == "" || first.IdempotencyKey != second.IdempotencyKey {
		t.Fatalf("幂等键应稳定一致: %q vs %q", first.IdempotencyKey, second.IdempotencyKey)
	}
}
