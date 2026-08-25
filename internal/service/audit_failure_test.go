package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"retentio/internal/clock"
	"retentio/internal/domain"
	"retentio/internal/store"
)

var errAuditStorageUnavailable = errors.New("SQL logic error: no such table: audit_events (1)")

type auditFailureRepository struct {
	store.Repository
	assetCreates int
	holdCreates  int
	auditWrites  int
}

func (r *auditFailureRepository) CreateAsset(context.Context, domain.DataAsset) error {
	r.assetCreates++
	return nil
}

func (r *auditFailureRepository) CreateHold(context.Context, domain.LegalHold) error {
	r.holdCreates++
	return nil
}

func (r *auditFailureRepository) AppendAudit(context.Context, domain.AuditEvent) error {
	r.auditWrites++
	return errAuditStorageUnavailable
}

type auditFailureTransactor struct {
	repo store.Repository
}

func (t auditFailureTransactor) WithinTx(ctx context.Context, fn func(store.Repository) error) error {
	return fn(t.repo)
}

func TestCreateOperationsPropagateAuditFailure(t *testing.T) {
	now := time.Date(2026, 8, 25, 9, 0, 0, 0, time.UTC)

	t.Run("asset registration", func(t *testing.T) {
		repo := &auditFailureRepository{}
		deps := Dependencies{Repository: repo, Transactor: auditFailureTransactor{repo: repo}}
		assets, err := NewAssetService(deps, clock.NewFixedClock(now))
		if err != nil {
			t.Fatalf("construct asset service: %v", err)
		}

		_, err = assets.Create(context.Background(), CreateAssetInput{
			Name:           "regulated export",
			Classification: domain.ClassificationRestricted,
			Tags:           []string{"case-42"},
			Owner:          "compliance",
			Actor:          "operator",
		})
		if !errors.Is(err, errAuditStorageUnavailable) {
			t.Fatalf("asset registration must return the audit storage error, got %v", err)
		}
		if repo.assetCreates != 1 || repo.auditWrites != 1 {
			t.Fatalf("expected one asset write and one audit attempt, got asset=%d audit=%d", repo.assetCreates, repo.auditWrites)
		}
	})

	t.Run("legal hold placement", func(t *testing.T) {
		repo := &auditFailureRepository{}
		deps := Dependencies{Repository: repo, Transactor: auditFailureTransactor{repo: repo}}
		holds, err := NewHoldService(deps, clock.NewFixedClock(now))
		if err != nil {
			t.Fatalf("construct hold service: %v", err)
		}

		_, err = holds.Place(context.Background(), PlaceHoldInput{
			Name:   "case hold",
			Tags:   []string{"case-42"},
			Reason: "active investigation",
			Actor:  "operator",
		})
		if !errors.Is(err, errAuditStorageUnavailable) {
			t.Fatalf("legal hold placement must return the audit storage error, got %v", err)
		}
		if repo.holdCreates != 1 || repo.auditWrites != 1 {
			t.Fatalf("expected one hold write and one audit attempt, got hold=%d audit=%d", repo.holdCreates, repo.auditWrites)
		}
	})
}
