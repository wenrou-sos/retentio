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

type failingExecutor struct {
	failures int
}

func (e *failingExecutor) Execute(_ context.Context, _ domain.DataAsset) error {
	if e.failures > 0 {
		e.failures--
		return errors.New("模拟清除失败")
	}
	return nil
}

func TestPurgeExecutionCompletesAsset(t *testing.T) {
	database := newTestStore(t)
	now := fixedTime()
	wallClock := clock.NewFixedClock(now)
	deps := Dependencies{Repository: database, Transactor: database}
	retention, _ := NewRetentionService(deps, wallClock, 100, 3)
	purge, err := NewPurgeService(deps, wallClock, nil, 100)
	if err != nil {
		t.Fatalf("构造清除服务失败: %v", err)
	}

	asset := seedDueAsset(t, database, now)
	if _, err := retention.Evaluate(context.Background(), "测试"); err != nil {
		t.Fatalf("评估失败: %v", err)
	}
	if _, err := retention.ScheduleDue(context.Background()); err != nil {
		t.Fatalf("调度失败: %v", err)
	}
	summary, err := purge.Execute(context.Background(), "测试")
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if summary.Completed != 1 {
		t.Fatalf("应有 1 个任务完成，实际 %d", summary.Completed)
	}
	got, err := database.GetAsset(context.Background(), asset.ID)
	if err != nil {
		t.Fatalf("查询资产失败: %v", err)
	}
	if got.Status != domain.AssetStatusPurged {
		t.Fatalf("资产应处于 purged，实际 %s", got.Status)
	}
}

func TestPurgeExecutionRetriesThenSucceeds(t *testing.T) {
	database := newTestStore(t)
	now := fixedTime()
	wallClock := clock.NewFixedClock(now)
	deps := Dependencies{Repository: database, Transactor: database}
	retention, _ := NewRetentionService(deps, wallClock, 100, 3)
	executor := &failingExecutor{failures: 1}
	purge, err := NewPurgeService(deps, wallClock, executor, 100)
	if err != nil {
		t.Fatalf("构造清除服务失败: %v", err)
	}

	seedDueAsset(t, database, now)
	if _, err := retention.Evaluate(context.Background(), "测试"); err != nil {
		t.Fatalf("评估失败: %v", err)
	}
	if _, err := retention.ScheduleDue(context.Background()); err != nil {
		t.Fatalf("调度失败: %v", err)
	}
	// 第一次执行失败，任务回到 scheduled。
	first, err := purge.Execute(context.Background(), "测试")
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if first.Failed != 1 {
		t.Fatalf("第一次应有 1 个失败，实际 %d", first.Failed)
	}
	// 推进时钟，等待退避后再次执行成功。
	advanced := clock.NewFixedClock(now.Add(2 * time.Second))
	purge2, _ := NewPurgeService(deps, advanced, executor, 100)
	second, err := purge2.Execute(context.Background(), "测试")
	if err != nil {
		t.Fatalf("第二次执行失败: %v", err)
	}
	if second.Completed != 1 {
		t.Fatalf("第二次应有 1 个完成，实际 %d", second.Completed)
	}
}

func seedDueAsset(t *testing.T, database *store.Store, now time.Time) domain.DataAsset {
	t.Helper()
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
	return *asset
}
