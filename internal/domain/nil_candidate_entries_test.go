package domain

import (
	"testing"
	"time"
)

func TestRetentionEvaluationSkipsNilCandidateEntries(t *testing.T) {
	now := time.Date(2026, 8, 26, 9, 0, 0, 0, time.UTC)
	asset := &DataAsset{
		ID:             AssetID("ast_nil_candidates"),
		Classification: ClassificationInternal,
		Tags:           []string{"regulated"},
		CreatedAt:      now.Add(-365 * 24 * time.Hour),
		LastAccessedAt: now.Add(-365 * 24 * time.Hour),
		Status:         AssetStatusActive,
	}
	selector := Selector{Classification: classificationPtr(ClassificationInternal)}
	policy, err := NewRetentionPolicy("internal retention", selector, 30*24*time.Hour, BasisSinceCreation, 10, false)
	if err != nil {
		t.Fatalf("create policy: %v", err)
	}
	hold, err := NewLegalHold("case hold", Selector{Tags: []string{"regulated"}}, "investigation", now)
	if err != nil {
		t.Fatalf("create hold: %v", err)
	}

	assertDoesNotPanic(t, "nil legal-hold entry", func() {
		decision := EvaluateRetention(asset, []*RetentionPolicy{policy}, []*LegalHold{nil, hold}, now)
		if decision.Outcome != OutcomeHeld {
			t.Fatalf("matching hold after nil entry should protect asset, got %s", decision.Outcome)
		}
	})

	assertDoesNotPanic(t, "nil policy entry", func() {
		decision := EvaluateRetention(asset, []*RetentionPolicy{nil, policy}, nil, now)
		if decision.Outcome != OutcomeDue || decision.Policy != policy {
			t.Fatalf("active policy after nil entry should be selected, got outcome=%s policy=%v", decision.Outcome, decision.Policy)
		}
	})
}

func assertDoesNotPanic(t *testing.T, scenario string, fn func()) {
	t.Helper()
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("%s panicked: %v", scenario, recovered)
		}
	}()
	fn()
}
