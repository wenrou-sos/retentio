package service

import (
	"context"
	"time"

	"retentio/internal/clock"
	"retentio/internal/domain"
	"retentio/internal/store"
)

// PurgeExecutor 抽象实际的清除动作。生产环境可对接真实存储介质的销毁，
// 测试环境可注入可控失败，以验证重试逻辑。
type PurgeExecutor interface {
	Execute(context.Context, domain.DataAsset) error
}

// NoopExecutor 是默认的清除执行器，直接成功，用于演示与本地开发。
type NoopExecutor struct{}

// Execute 始终返回成功。
func (NoopExecutor) Execute(_ context.Context, _ domain.DataAsset) error {
	return nil
}

// PurgeService 负责领取到期的清除任务并执行，处理重试与终态。
type PurgeService struct {
	repo      store.Repository
	tx        Transactor
	clock     clock.Clock
	executor  PurgeExecutor
	batchSize int
}

// ExecutionSummary 汇总一次执行循环的结果。
type ExecutionSummary struct {
	Processed int
	Completed int
	Failed    int
	Cancelled int
}

// NewPurgeService 构造清除执行服务。
func NewPurgeService(deps Dependencies, wallClock clock.Clock, executor PurgeExecutor, batchSize int) (*PurgeService, error) {
	if err := deps.validate(); err != nil {
		return nil, err
	}
	if executor == nil {
		executor = NoopExecutor{}
	}
	if batchSize < 1 {
		return nil, domain.NewValidationError("批处理大小必须至少为 1")
	}
	return &PurgeService{
		repo:      deps.Repository,
		tx:        deps.Transactor,
		clock:     wallClock,
		executor:  executor,
		batchSize: batchSize,
	}, nil
}

// Execute 领取到期且可执行的任务，逐条在事务内执行并记录结果。
func (s *PurgeService) Execute(ctx context.Context, actor string) (ExecutionSummary, error) {
	now := s.clock.Now()
	jobs, err := s.repo.ListPurgeJobs(ctx, store.PurgeJobFilter{Status: domain.PurgeJobScheduled, Limit: s.batchSize})
	if err != nil {
		return ExecutionSummary{}, err
	}
	var summary ExecutionSummary
	for i := range jobs {
		jobID := jobs[i].ID
		done, err := s.executeOne(ctx, jobID, actor, now)
		if err != nil {
			return summary, err
		}
		summary.Processed++
		switch done {
		case domain.PurgeJobCompleted:
			summary.Completed++
		case domain.PurgeJobFailed:
			summary.Failed++
		case domain.PurgeJobCancelled:
			summary.Cancelled++
		}
	}
	return summary, nil
}

// List 分页查询清除任务。
func (s *PurgeService) List(ctx context.Context, filter store.PurgeJobFilter, page Page) ([]domain.PurgeJob, error) {
	page = page.normalized(500)
	filter.Limit = page.Limit
	filter.Offset = page.Offset
	return s.repo.ListPurgeJobs(ctx, filter)
}

// executeOne 在事务内执行单条任务，返回任务最终状态。
func (s *PurgeService) executeOne(ctx context.Context, jobID domain.PurgeJobID, actor string, now time.Time) (domain.PurgeJobStatus, error) {
	var finalStatus domain.PurgeJobStatus
	err := s.tx.WithinTx(ctx, func(repo store.Repository) error {
		job, err := repo.GetPurgeJob(ctx, jobID)
		if err != nil {
			return err
		}
		if job.Status != domain.PurgeJobScheduled {
			finalStatus = job.Status
			return nil
		}
		if job.NextAttemptAt.After(now) {
			finalStatus = job.Status
			return nil
		}
		if err := job.Claim(now); err != nil {
			return err
		}
		if err := repo.UpdatePurgeJob(ctx, job); err != nil {
			return err
		}

		asset, err := repo.GetAsset(ctx, job.AssetID)
		if err != nil {
			return err
		}
		holds, err := repo.ListHolds(ctx, store.HoldFilter{Status: domain.HoldStatusActive, Limit: 500})
		if err != nil {
			return err
		}
		if !s.assetEligibleForPurge(asset, holds) {
			if err := job.Cancel(now); err != nil {
				return err
			}
			if err := repo.UpdatePurgeJob(ctx, job); err != nil {
				return err
			}
			finalStatus = domain.PurgeJobCancelled
			return repo.AppendAudit(ctx, *domain.NewAuditEvent(domain.ActionPurgeCancelled, actor,
				"purge_job", string(job.ID), map[string]string{
					"asset_id": string(job.AssetID),
					"reason":   "资产不再满足清除条件",
				}, now))
		}

		if err := s.executor.Execute(ctx, asset); err != nil {
			if failErr := job.Fail(err.Error(), now); failErr != nil {
				return failErr
			}
			if err := repo.UpdatePurgeJob(ctx, job); err != nil {
				return err
			}
			finalStatus = domain.PurgeJobFailed
			return repo.AppendAudit(ctx, *domain.NewAuditEvent(domain.ActionPurgeFailed, actor,
				"purge_job", string(job.ID), map[string]string{
					"asset_id": string(job.AssetID),
					"error":    err.Error(),
				}, now))
		}

		if err := asset.MarkPurged(); err != nil {
			return err
		}
		if err := repo.UpdateAsset(ctx, asset); err != nil {
			return err
		}
		if err := job.Complete(now); err != nil {
			return err
		}
		if err := repo.UpdatePurgeJob(ctx, job); err != nil {
			return err
		}
		finalStatus = domain.PurgeJobCompleted
		return repo.AppendAudit(ctx, *domain.NewAuditEvent(domain.ActionPurgeCompleted, actor,
			"purge_job", string(job.ID), map[string]string{
				"asset_id": string(job.AssetID),
			}, now))
	})
	return finalStatus, err
}

// assetEligibleForPurge 判断资产是否仍满足清除条件：处于 purge_approved 且无活跃法定保留。
// 复核必须与法定保留的全部选择条件保持一致，即同时考虑分类与标签，
// 否则在任务进入待执行状态后新增的标签级法定保留将无法阻断清除。
func (s *PurgeService) assetEligibleForPurge(asset domain.DataAsset, holds []domain.LegalHold) bool {
	if asset.Status != domain.AssetStatusPurgeApproved {
		return false
	}
	return !domain.IsHeld(toHoldPointers(holds), asset.Classification, asset.Tags)
}

// Retry 人工重试一条失败的任务，重置尝试次数并重新调度。
func (s *PurgeService) Retry(ctx context.Context, id domain.PurgeJobID, actor string) (domain.PurgeJob, error) {
	now := s.clock.Now()
	var job domain.PurgeJob
	err := s.tx.WithinTx(ctx, func(repo store.Repository) error {
		existing, err := repo.GetPurgeJob(ctx, id)
		if err != nil {
			return err
		}
		if err := existing.Retry(now); err != nil {
			return err
		}
		if err := repo.UpdatePurgeJob(ctx, existing); err != nil {
			return err
		}
		if err := repo.AppendAudit(ctx, *domain.NewAuditEvent(domain.ActionPurgeRetried, actor,
			"purge_job", string(id), map[string]string{
				"asset_id": string(existing.AssetID),
			}, now)); err != nil {
			return err
		}
		job = existing
		return nil
	})
	if err != nil {
		return domain.PurgeJob{}, err
	}
	return job, nil
}
