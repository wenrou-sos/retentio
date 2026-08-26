package service

import (
	"context"
	"strconv"
	"strings"
	"time"

	"retentio/internal/clock"
	"retentio/internal/domain"
	"retentio/internal/store"
)

// PolicyService 负责留存策略的创建、查询与禁用。
type PolicyService struct {
	repo  store.Repository
	tx    Transactor
	clock clock.Clock
}

// CreatePolicyInput 是创建留存策略的输入。
type CreatePolicyInput struct {
	Name           string
	Classification *domain.Classification
	Tags           []string
	Retention      time.Duration
	Basis          domain.RetentionBasis
	Priority       int
	Default        bool
	Actor          string
}

// NewPolicyService 构造策略服务。
func NewPolicyService(deps Dependencies, wallClock clock.Clock) (*PolicyService, error) {
	if err := deps.validate(); err != nil {
		return nil, err
	}
	return &PolicyService{repo: deps.Repository, tx: deps.Transactor, clock: wallClock}, nil
}

// Create 创建一条新的留存策略并写入审计。
func (s *PolicyService) Create(ctx context.Context, input CreatePolicyInput) (domain.RetentionPolicy, error) {
	selector := domain.Selector{Classification: input.Classification, Tags: input.Tags}
	policy, err := domain.NewRetentionPolicy(strings.TrimSpace(input.Name), selector,
		input.Retention, input.Basis, input.Priority, input.Default)
	if err != nil {
		return domain.RetentionPolicy{}, err
	}
	err = s.tx.WithinTx(ctx, func(repo store.Repository) error {
		if err := repo.CreatePolicy(ctx, *policy); err != nil {
			return err
		}
		return repo.AppendAudit(ctx, *domain.NewAuditEvent(domain.ActionPolicyCreated, input.Actor,
			"policy", string(policy.ID), map[string]string{
				"name":     policy.Name,
				"priority": strconv.Itoa(policy.Priority),
			}, s.clock.Now()))
	})
	if err != nil {
		return domain.RetentionPolicy{}, err
	}
	return *policy, nil
}

// Get 按标识查询策略。
func (s *PolicyService) Get(ctx context.Context, id domain.PolicyID) (domain.RetentionPolicy, error) {
	return s.repo.GetPolicy(ctx, id)
}

// List 分页查询策略。
func (s *PolicyService) List(ctx context.Context, filter store.PolicyFilter, page Page) ([]domain.RetentionPolicy, error) {
	page = page.normalized(500)
	filter.Limit = page.Limit
	filter.Offset = page.Offset
	return s.repo.ListPolicies(ctx, filter)
}

// Disable 禁用策略。禁用后周期性评估会自动将受影响的资产重新评估。
func (s *PolicyService) Disable(ctx context.Context, id domain.PolicyID, actor string) (domain.RetentionPolicy, error) {
	now := s.clock.Now()
	var policy domain.RetentionPolicy
	err := s.tx.WithinTx(ctx, func(repo store.Repository) error {
		existing, err := repo.GetPolicy(ctx, id)
		if err != nil {
			return err
		}
		existing.Disable()
		if err := repo.UpdatePolicyStatus(ctx, id, existing.Status); err != nil {
			return err
		}
		if err := repo.AppendAudit(ctx, *domain.NewAuditEvent(domain.ActionPolicyDisabled, actor,
			"policy", string(id), map[string]string{"name": existing.Name}, now)); err != nil {
			return err
		}
		policy = existing
		return nil
	})
	if err != nil {
		return domain.RetentionPolicy{}, err
	}
	return policy, nil
}
