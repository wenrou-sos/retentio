package domain

import (
	"testing"
	"time"
)

func TestParseRetentionDuration(t *testing.T) {
	cases := []struct {
		raw     string
		want    time.Duration
		wantErr bool
	}{
		{"90d", 90 * 24 * time.Hour, false},
		{"7y", 7 * 365 * 24 * time.Hour, false},
		{"12h", 12 * time.Hour, false},
		{"30m", 30 * time.Minute, false},
		{"45s", 45 * time.Second, false},
		{"0d", 0, true},
		{"-5d", 0, true},
		{"abc", 0, true},
		{"", 0, true},
	}
	for _, tc := range cases {
		got, err := ParseRetentionDuration(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Errorf("ParseRetentionDuration(%q) 应报错", tc.raw)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseRetentionDuration(%q) 报错: %v", tc.raw, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseRetentionDuration(%q) = %v, 期望 %v", tc.raw, got, tc.want)
		}
	}
}

func TestChoosePolicyPrefersHighestPriorityActive(t *testing.T) {
	selector := Selector{Classification: classificationPtr(ClassificationInternal)}
	low, _ := NewRetentionPolicy("低优先级", selector, time.Hour, BasisSinceCreation, 1, false)
	high, _ := NewRetentionPolicy("高优先级", selector, time.Hour, BasisSinceCreation, 10, false)
	disabled, _ := NewRetentionPolicy("已禁用", selector, time.Hour, BasisSinceCreation, 100, false)
	disabled.Disable()

	chosen := ChoosePolicy([]*RetentionPolicy{low, high, disabled})
	if chosen == nil || chosen.ID != high.ID {
		t.Fatalf("应选择高优先级策略，实际 %v", chosen)
	}
}

func TestPolicyDeadlineBasis(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	asset := &DataAsset{
		CreatedAt:      now,
		LastAccessedAt: now.Add(10 * 24 * time.Hour),
	}
	selector := Selector{Classification: classificationPtr(ClassificationPublic)}
	creationPolicy, _ := NewRetentionPolicy("自创建", selector, 30*24*time.Hour, BasisSinceCreation, 1, false)
	accessPolicy, _ := NewRetentionPolicy("自访问", selector, 30*24*time.Hour, BasisSinceLastAccess, 1, false)
	if got := creationPolicy.Deadline(asset); !got.Equal(now.Add(30 * 24 * time.Hour)) {
		t.Fatalf("自创建起算到期时间错误: %v", got)
	}
	if got := accessPolicy.Deadline(asset); !got.Equal(now.Add(40 * 24 * time.Hour)) {
		t.Fatalf("自访问起算到期时间错误: %v", got)
	}
}

func classificationPtr(c Classification) *Classification {
	return &c
}
