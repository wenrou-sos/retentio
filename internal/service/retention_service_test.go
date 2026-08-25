package service

import (
	"context"
	"testing"
	"time"

	"retentio/internal/clock"
	"retentio/internal/domain"
	"retentio/internal/store"
)

func TestEvaluateCreatesIdempotentPurgeJob(t *testing.T) {
	database := newTestStore(t)
	now := fixedTime()
	wallClock := clock.NewFixedClock(now)
	deps := Dependencies{Repository: database, Transactor: database}
	retention, err := NewRetentionService(deps, wallClock, 100, 3)
	if err != nil {
		t.Fatalf("构造评估服务失败: %v", err)
	}

	asset, err := domain.NewDataAsset("历史备份", domain.ClassificationInternal, nil, "平台组", now)
	if err != nil {
		t.Fatalf("创建资产失败: %v", err)
	}
	asset.CreatedAt = now.Add(-365 * 24 * time.Hour)
	if err := database.CreateAsset(context.Background(), *asset); err != nil {
		t.Fatalf("写入资产失败: %v", err)
	}
	selector := domain.Selector{Classification: classificationPtr(domain.ClassificationInternal)}
	policy, err := domain.NewRetentionPolicy("内部数据", selector, 30*24*time.Hour, domain.BasisSinceCreation, 1, false)
	if err != nil {
		t.Fatalf("创建策略失败: %v", err)
	}
	if err := database.CreatePolicy(context.Background(), *policy); err != nil {
		t.Fatalf("写入策略失败: %v", err)
	}

	summary, err := retention.Evaluate(context.Background(), "测试")
	if err != nil {
		t.Fatalf("评估失败: %v", err)
	}
	if summary.Approved != 1 {
		t.Fatalf("应有 1 个资产被批准清除，实际 %d", summary.Approved)
	}
	jobs, err := database.ListPurgeJobs(context.Background(), store.PurgeJobFilter{})
	if err != nil {
		t.Fatalf("查询任务失败: %v", err)
	}
	if len(jobs) != 1 {
		t.Fatalf("应生成 1 个清除任务，实际 %d", len(jobs))
	}

	// 再次评估应保持幂等，不产生重复任务。
	if _, err := retention.Evaluate(context.Background(), "测试"); err != nil {
		t.Fatalf("重复评估失败: %v", err)
	}
	jobs, err = database.ListPurgeJobs(context.Background(), store.PurgeJobFilter{})
	if err != nil {
		t.Fatalf("查询任务失败: %v", err)
	}
	if len(jobs) != 1 {
		t.Fatalf("重复评估后应仍为 1 个任务，实际 %d", len(jobs))
	}
}

func TestLegalHoldBlocksPurge(t *testing.T) {
	database := newTestStore(t)
	now := fixedTime()
	wallClock := clock.NewFixedClock(now)
	deps := Dependencies{Repository: database, Transactor: database}
	retention, err := NewRetentionService(deps, wallClock, 100, 3)
	if err != nil {
		t.Fatalf("构造评估服务失败: %v", err)
	}
	holdService, err := NewHoldService(deps, wallClock)
	if err != nil {
		t.Fatalf("构造法定保留服务失败: %v", err)
	}

	asset, _ := domain.NewDataAsset("历史备份", domain.ClassificationInternal, nil, "平台组", now)
	asset.CreatedAt = now.Add(-365 * 24 * time.Hour)
	if err := database.CreateAsset(context.Background(), *asset); err != nil {
		t.Fatalf("写入资产失败: %v", err)
	}
	selector := domain.Selector{Classification: classificationPtr(domain.ClassificationInternal)}
	policy, _ := domain.NewRetentionPolicy("内部数据", selector, 30*24*time.Hour, domain.BasisSinceCreation, 1, false)
	if err := database.CreatePolicy(context.Background(), *policy); err != nil {
		t.Fatalf("写入策略失败: %v", err)
	}

	if _, err := retention.Evaluate(context.Background(), "测试"); err != nil {
		t.Fatalf("评估失败: %v", err)
	}
	if _, err := holdService.Place(context.Background(), PlaceHoldInput{
		Name:           "合规调查",
		Classification: classificationPtr(domain.ClassificationInternal),
		Reason:         "调查中",
		Actor:          "测试",
	}); err != nil {
		t.Fatalf("创建法定保留失败: %v", err)
	}
	summary, err := retention.Evaluate(context.Background(), "测试")
	if err != nil {
		t.Fatalf("重新评估失败: %v", err)
	}
	if summary.Cancelled != 1 {
		t.Fatalf("法定保留应取消 1 个任务，实际 %d", summary.Cancelled)
	}
	got, err := database.GetAsset(context.Background(), asset.ID)
	if err != nil {
		t.Fatalf("查询资产失败: %v", err)
	}
	if got.Status != domain.AssetStatusRetained {
		t.Fatalf("资产应处于 retained，实际 %s", got.Status)
	}
}

func classificationPtr(c domain.Classification) *domain.Classification {
	return &c
}
