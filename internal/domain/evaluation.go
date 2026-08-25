package domain

import (
	"fmt"
	"time"
)

// RetentionOutcome 表示一次留存评估对单个资产得出的结论。
type RetentionOutcome string

const (
	OutcomeNoPolicy RetentionOutcome = "no_policy"
	OutcomeNotDue   RetentionOutcome = "not_due"
	OutcomeHeld     RetentionOutcome = "held"
	OutcomeDue      RetentionOutcome = "due"
)

// RetentionDecision 是留存评估的产出：资产是否到期、由哪条策略触发、何时到期，
// 以及用于幂等去重的稳定键。
type RetentionDecision struct {
	Outcome        RetentionOutcome
	Policy         *RetentionPolicy
	Deadline       time.Time
	IdempotencyKey string
}

// EvaluateRetention 对单个资产执行留存评估。policies 应已包含所有 active 策略，
// holds 应已包含所有 active 法定保留。评估本身是纯函数，便于确定性测试。
func EvaluateRetention(asset *DataAsset, policies []*RetentionPolicy, holds []*LegalHold, now time.Time) RetentionDecision {
	if asset == nil || asset.IsPurged() {
		return RetentionDecision{Outcome: OutcomeNoPolicy}
	}
	if IsHeld(holds, asset.Classification, asset.Tags) {
		return RetentionDecision{Outcome: OutcomeHeld}
	}
	policy := ChoosePolicy(policies)
	if policy == nil {
		return RetentionDecision{Outcome: OutcomeNoPolicy}
	}
	deadline := policy.Deadline(asset)
	if now.Before(deadline) {
		return RetentionDecision{
			Outcome:  OutcomeNotDue,
			Policy:   policy,
			Deadline: deadline,
		}
	}
	return RetentionDecision{
		Outcome:        OutcomeDue,
		Policy:         policy,
		Deadline:       deadline,
		IdempotencyKey: idempotencyKey(asset.ID, policy.ID, deadline),
	}
}

// idempotencyKey 生成稳定幂等键：同一资产、同一策略、同一天到期时键相同，
// 从而保证重复评估不会产生重复任务。
func idempotencyKey(assetID AssetID, policyID PolicyID, deadline time.Time) string {
	day := deadline.UTC().Format("2006-01-02")
	return fmt.Sprintf("%s:%s:%s", assetID, policyID, day)
}

// EvaluateAll 对一组资产执行留存评估，返回每个资产对应的决策。
func EvaluateAll(assets []*DataAsset, policies []*RetentionPolicy, holds []*LegalHold, now time.Time) map[AssetID]RetentionDecision {
	results := make(map[AssetID]RetentionDecision, len(assets))
	for _, asset := range assets {
		if asset == nil {
			continue
		}
		results[asset.ID] = EvaluateRetention(asset, policies, holds, now)
	}
	return results
}
