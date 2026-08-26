package domain

import (
	"testing"
	"time"
)

func TestSelectorMatchesAnyTag(t *testing.T) {
	classification := ClassificationInternal
	selector := Selector{Classification: &classification, Tags: []string{"legal", "finance"}}
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	asset, err := NewDataAsset("finance-record", ClassificationInternal, []string{"finance"}, "owner", now)
	if err != nil { t.Fatalf("创建资产失败: %v", err) }
	policy, err := NewRetentionPolicy("tag-policy", selector, 24*time.Hour, BasisSinceCreation, 1, false)
	if err != nil { t.Fatalf("创建策略失败: %v", err) }
	if !policy.Matches(ClassificationInternal, asset.Tags) { t.Fatal("多标签策略应匹配非首个标签") }
	if EvaluateRetention(asset, []*RetentionPolicy{policy}, nil, now.Add(48*time.Hour)).Outcome != OutcomeDue { t.Fatal("资产应按策略到期") }
	hold, err := NewLegalHold("tag-hold", selector, "legal review", now)
	if err != nil { t.Fatalf("创建法定保留失败: %v", err) }
	if !IsHeld([]*LegalHold{hold}, ClassificationInternal, asset.Tags) { t.Fatal("多标签法定保留应匹配非首个标签") }
	if policy.Matches(ClassificationPublic, []string{"finance"}) { t.Fatal("分类不匹配时不应匹配") }
}
