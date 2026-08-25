package service

import (
	"context"
	"testing"
	"time"

	"retentio/internal/clock"
	"retentio/internal/domain"
)

type recordingPurgeExecutor struct {
	calls int
}

func (e *recordingPurgeExecutor) Execute(_ context.Context, _ domain.DataAsset) error {
	e.calls++
	return nil
}

func TestPurgeExecutionHonorsTagHoldAddedAfterScheduling(t *testing.T) {
	database := newTestStore(t)
	now := fixedTime()
	wallClock := clock.NewFixedClock(now)
	deps := Dependencies{Repository: database, Transactor: database}
	retention, err := NewRetentionService(deps, wallClock, 100, 3)
	if err != nil {
		t.Fatalf("构造留存服务失败: %v", err)
	}
	executor := &recordingPurgeExecutor{}
	purge, err := NewPurgeService(deps, wallClock, executor, 100)
	if err != nil {
		t.Fatalf("构造清除服务失败: %v", err)
	}

	asset, err := domain.NewDataAsset("诉讼证据归档", domain.ClassificationInternal, []string{"case-42"}, "合规组", now)
	if err != nil {
		t.Fatalf("创建资产失败: %v", err)
	}
	asset.CreatedAt = now.Add(-365 * 24 * time.Hour)
	if err := database.CreateAsset(context.Background(), *asset); err != nil {
		t.Fatalf("写入资产失败: %v", err)
	}
	classification := domain.ClassificationInternal
	policy, err := domain.NewRetentionPolicy("内部归档", domain.Selector{Classification: &classification}, 30*24*time.Hour, domain.BasisSinceCreation, 1, false)
	if err != nil {
		t.Fatalf("创建策略失败: %v", err)
	}
	if err := database.CreatePolicy(context.Background(), *policy); err != nil {
		t.Fatalf("写入策略失败: %v", err)
	}
	if _, err := retention.Evaluate(context.Background(), "测试"); err != nil {
		t.Fatalf("评估失败: %v", err)
	}
	if _, err := retention.ScheduleDue(context.Background()); err != nil {
		t.Fatalf("调度失败: %v", err)
	}

	hold, err := domain.NewLegalHold("案件保留", domain.Selector{Tags: []string{"case-42"}}, "诉讼材料不得清除", now)
	if err != nil {
		t.Fatalf("创建法定保留失败: %v", err)
	}
	if err := database.CreateHold(context.Background(), *hold); err != nil {
		t.Fatalf("写入法定保留失败: %v", err)
	}

	summary, err := purge.Execute(context.Background(), "测试")
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if executor.calls != 0 {
		t.Fatalf("匹配标签法定保留的资产不应执行清除，实际调用 %d 次", executor.calls)
	}
	if summary.Cancelled != 1 || summary.Completed != 0 {
		t.Fatalf("任务应被取消而非完成，汇总为 %+v", summary)
	}
}
