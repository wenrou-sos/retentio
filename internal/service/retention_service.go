package service

import (
	"context"
	"strconv"
	"time"

	"retentio/internal/clock"
	"retentio/internal/domain"
	"retentio/internal/store"
)

// RetentionService 是留存治理的评估与调度引擎。它根据生效策略与法定保留，
// 判定每个资产是否到期，维护资产状态，并以幂等方式生成清除任务。
type RetentionService struct {
	repo        store.Repository
	tx          Transactor
	clock       clock.Clock
	batchSize   int
	maxAttempts int
}

// EvaluationSummary 汇总一次评估的结果，便于观察与审计。
type EvaluationSummary struct {
	Evaluated int
	Held      int
	Approved  int
	Scheduled int
	Reverted  int
	Cancelled int
}

// NewRetentionService 构造评估引擎。
func NewRetentionService(deps Dependencies, wallClock clock.Clock, batchSize, maxAttempts int) (*RetentionService, error) {
	if err := deps.validate(); err != nil {
		return nil, err
	}
	if batchSize < 1 {
		return nil, domain.NewValidationError("批处理大小必须至少为 1")
	}
	if maxAttempts < 1 {
		return nil, domain.NewValidationError("最大尝试次数必须至少为 1")
	}
	return &RetentionService{
		repo:        deps.Repository,
		tx:          deps.Transactor,
		clock:       wallClock,
		batchSize:   batchSize,
		maxAttempts: maxAttempts,
	}, nil
}

// Evaluate 遍历所有资产执行留存评估，并在单个资产事务内应用结果。
// 评估具备幂等性：重复运行不会产生重复清除任务。
func (s *RetentionService) Evaluate(ctx context.Context, actor string) (EvaluationSummary, error) {
	now := s.clock.Now()
	policies, err := s.repo.ListPolicies(ctx, store.PolicyFilter{Status: domain.PolicyStatusActive, Limit: 500})
	if err != nil {
		return EvaluationSummary{}, err
	}
	holds, err := s.repo.ListHolds(ctx, store.HoldFilter{Status: domain.HoldStatusActive, Limit: 500})
	if err != nil {
		return EvaluationSummary{}, err
	}
	policyPtrs := toPolicyPointers(policies)
	holdPtrs := toHoldPointers(holds)

	var summary EvaluationSummary
	offset := 0
	for {
		assets, err := s.repo.ListAssets(ctx, store.AssetFilter{Limit: s.batchSize, Offset: offset})
		if err != nil {
			return EvaluationSummary{}, err
		}
		if len(assets) == 0 {
			break
		}
		for i := range assets {
			decision := domain.EvaluateRetention(&assets[i], policyPtrs, holdPtrs, now)
			if err := s.applyDecision(ctx, assets[i].ID, decision, actor, now, &summary); err != nil {
				return EvaluationSummary{}, err
			}
		}
		summary.Evaluated += len(assets)
		if len(assets) < s.batchSize {
			break
		}
		offset += len(assets)
	}
	_ = s.repo.AppendAudit(ctx, *domain.NewAuditEvent(domain.ActionEvaluationRun, actor,
		"evaluation", "", map[string]string{
			"evaluated": strconv.Itoa(summary.Evaluated),
			"approved":  strconv.Itoa(summary.Approved),
			"scheduled": strconv.Itoa(summary.Scheduled),
		}, now))
	return summary, nil
}

// applyDecision 在单个资产事务内应用评估结论。
func (s *RetentionService) applyDecision(ctx context.Context, assetID domain.AssetID, decision domain.RetentionDecision, actor string, now time.Time, summary *EvaluationSummary) error {
	return s.tx.WithinTx(ctx, func(repo store.Repository) error {
		current, err := repo.GetAsset(ctx, assetID)
		if err != nil {
			return err
		}
		switch decision.Outcome {
		case domain.OutcomeHeld:
			if current.Status != domain.AssetStatusRetained {
				if err := current.MarkRetained(); err != nil {
					return err
				}
				if err := repo.UpdateAsset(ctx, current); err != nil {
					return err
				}
				summary.Held++
			}
			if err := cancelActiveJobs(ctx, repo, current.ID, actor, now, summary); err != nil {
				return err
			}
		case domain.OutcomeDue:
			if current.Status != domain.AssetStatusPurgeApproved {
				if err := current.MarkPurgeApproved(); err != nil {
					return err
				}
				if err := repo.UpdateAsset(ctx, current); err != nil {
					return err
				}
				summary.Approved++
			}
			if err := s.ensurePurgeJob(ctx, repo, current, decision, actor, now, summary); err != nil {
				return err
			}
		case domain.OutcomeNotDue, domain.OutcomeNoPolicy:
			if current.Status == domain.AssetStatusPurgeApproved || current.Status == domain.AssetStatusRetained {
				if err := current.MarkActive(); err != nil {
					return err
				}
				if err := repo.UpdateAsset(ctx, current); err != nil {
					return err
				}
				summary.Reverted++
			}
			if err := cancelActiveJobs(ctx, repo, current.ID, actor, now, summary); err != nil {
				return err
			}
		}
		return nil
	})
}

// ensurePurgeJob 幂等创建清除任务，重复评估时跳过已存在的任务。
func (s *RetentionService) ensurePurgeJob(ctx context.Context, repo store.Repository, asset domain.DataAsset, decision domain.RetentionDecision, actor string, now time.Time, summary *EvaluationSummary) error {
	if decision.Policy == nil {
		return nil
	}
	job, err := domain.NewPurgeJob(asset.ID, decision.Policy.ID, decision.Deadline,
		decision.IdempotencyKey, s.maxAttempts, now)
	if err != nil {
		return err
	}
	if err := repo.CreatePurgeJob(ctx, *job); err != nil {
		if domain.IsKind(err, domain.ErrConflict) {
			return nil
		}
		return err
	}
	summary.Scheduled++
	return repo.AppendAudit(ctx, *domain.NewAuditEvent(domain.ActionPurgeScheduled, actor,
		"purge_job", string(job.ID), map[string]string{"asset_id": string(asset.ID)}, now))
}

// ScheduleDue 将待处理任务调度为 scheduled，供执行器领取。
func (s *RetentionService) ScheduleDue(ctx context.Context) (int, error) {
	now := s.clock.Now()
	jobs, err := s.repo.ListPurgeJobs(ctx, store.PurgeJobFilter{Status: domain.PurgeJobPending, Limit: s.batchSize})
	if err != nil {
		return 0, err
	}
	scheduled := 0
	for i := range jobs {
		job := jobs[i]
		if err := s.tx.WithinTx(ctx, func(repo store.Repository) error {
			current, err := repo.GetPurgeJob(ctx, job.ID)
			if err != nil {
				return err
			}
			if current.Status != domain.PurgeJobPending {
				return nil
			}
			if err := current.Schedule(now); err != nil {
				return err
			}
			return repo.UpdatePurgeJob(ctx, current)
		}); err != nil {
			return 0, err
		}
		scheduled++
	}
	return scheduled, nil
}

// cancelActiveJobs 取消资产的未完结清除任务，并记录审计。
func cancelActiveJobs(ctx context.Context, repo store.Repository, assetID domain.AssetID, actor string, now time.Time, summary *EvaluationSummary) error {
	jobs, err := repo.ListActivePurgeJobsForAsset(ctx, assetID)
	if err != nil {
		return err
	}
	for i := range jobs {
		job := jobs[i]
		if err := job.Cancel(now); err != nil {
			return err
		}
		if err := repo.UpdatePurgeJob(ctx, job); err != nil {
			return err
		}
		if err := repo.AppendAudit(ctx, *domain.NewAuditEvent(domain.ActionPurgeCancelled, actor,
			"purge_job", string(job.ID), map[string]string{"asset_id": string(assetID)}, now)); err != nil {
			return err
		}
		summary.Cancelled++
	}
	return nil
}

// toPolicyPointers 将值切片转换为指针切片。
func toPolicyPointers(policies []domain.RetentionPolicy) []*domain.RetentionPolicy {
	pointers := make([]*domain.RetentionPolicy, len(policies))
	for i := range policies {
		pointers[i] = &policies[i]
	}
	return pointers
}

// toHoldPointers 将值切片转换为指针切片。
func toHoldPointers(holds []domain.LegalHold) []*domain.LegalHold {
	pointers := make([]*domain.LegalHold, len(holds))
	for i := range holds {
		pointers[i] = &holds[i]
	}
	return pointers
}
