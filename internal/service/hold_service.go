package service

import (
	"context"
	"strings"

	"retentio/internal/clock"
	"retentio/internal/domain"
	"retentio/internal/store"
)

// HoldService 负责法定保留的创建、释放与查询。
// 法定保留本身是声明式约束，其对资产的阻断由评估引擎在每次评估时执行。
type HoldService struct {
	repo  store.Repository
	tx    Transactor
	clock clock.Clock
}

// PlaceHoldInput 是创建法定保留的输入。
type PlaceHoldInput struct {
	Name           string
	Classification *domain.Classification
	Tags           []string
	Reason         string
	Actor          string
}

// NewHoldService 构造法定保留服务。
func NewHoldService(deps Dependencies, wallClock clock.Clock) (*HoldService, error) {
	if err := deps.validate(); err != nil {
		return nil, err
	}
	return &HoldService{repo: deps.Repository, tx: deps.Transactor, clock: wallClock}, nil
}

// Place 创建一条法定保留并写入审计。
func (s *HoldService) Place(ctx context.Context, input PlaceHoldInput) (domain.LegalHold, error) {
	now := s.clock.Now()
	selector := domain.Selector{Classification: input.Classification, Tags: input.Tags}
	hold, err := domain.NewLegalHold(strings.TrimSpace(input.Name), selector,
		strings.TrimSpace(input.Reason), now)
	if err != nil {
		return domain.LegalHold{}, err
	}
	err = s.tx.WithinTx(ctx, func(repo store.Repository) error {
		if err := repo.CreateHold(ctx, *hold); err != nil {
			return err
		}
		_ = repo.AppendAudit(ctx, *domain.NewAuditEvent(domain.ActionHoldPlaced, input.Actor,
			"legal_hold", string(hold.ID), map[string]string{
				"name":   hold.Name,
				"reason": hold.Reason,
			}, now))
		return nil
	})
	if err != nil {
		return domain.LegalHold{}, err
	}
	return *hold, nil
}

// Release 释放一条法定保留。
func (s *HoldService) Release(ctx context.Context, id domain.HoldID, actor string) (domain.LegalHold, error) {
	now := s.clock.Now()
	var hold domain.LegalHold
	err := s.tx.WithinTx(ctx, func(repo store.Repository) error {
		existing, err := repo.GetHold(ctx, id)
		if err != nil {
			return err
		}
		if !existing.IsActive() {
			return domain.NewConflictError("法定保留已释放，不能重复释放")
		}
		existing.Release(now)
		if err := repo.UpdateHold(ctx, existing); err != nil {
			return err
		}
		if err := repo.AppendAudit(ctx, *domain.NewAuditEvent(domain.ActionHoldReleased, actor,
			"legal_hold", string(id), map[string]string{"name": existing.Name}, now)); err != nil {
			return err
		}
		hold = existing
		return nil
	})
	if err != nil {
		return domain.LegalHold{}, err
	}
	return hold, nil
}

// List 分页查询法定保留。
func (s *HoldService) List(ctx context.Context, filter store.HoldFilter, page Page) ([]domain.LegalHold, error) {
	page = page.normalized(500)
	filter.Limit = page.Limit
	filter.Offset = page.Offset
	return s.repo.ListHolds(ctx, filter)
}
