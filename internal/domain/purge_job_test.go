package domain

import (
	"testing"
	"time"
)

func TestPurgeJobLifecycle(t *testing.T) {
	now := time.Now()
	job, err := NewPurgeJob("ast_1", "pol_1", now.Add(-time.Hour), "key", 3, now)
	if err != nil {
		t.Fatalf("创建任务失败: %v", err)
	}
	if job.Status != PurgeJobPending {
		t.Fatalf("初始状态应为 pending，实际 %s", job.Status)
	}
	if err := job.Schedule(now); err != nil {
		t.Fatalf("调度失败: %v", err)
	}
	if err := job.Claim(now); err != nil {
		t.Fatalf("领取失败: %v", err)
	}
	if job.Attempts != 1 {
		t.Fatalf("领取后尝试次数应为 1，实际 %d", job.Attempts)
	}
	if err := job.Complete(now); err != nil {
		t.Fatalf("完成失败: %v", err)
	}
}

func TestPurgeJobFailRetriesThenTerminates(t *testing.T) {
	now := time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
	job, _ := NewPurgeJob("ast_1", "pol_1", now, "key", 3, now)
	_ = job.Schedule(now)
	_ = job.Claim(now)

	if err := job.Fail("执行失败", now); err != nil {
		t.Fatalf("失败处理报错: %v", err)
	}
	if job.Status != PurgeJobScheduled {
		t.Fatalf("未达上限应回到 scheduled，实际 %s", job.Status)
	}
	_ = job.Claim(now.Add(time.Second))
	if err := job.Fail("再次失败", now.Add(time.Second)); err != nil {
		t.Fatalf("失败处理报错: %v", err)
	}
	_ = job.Claim(now.Add(3 * time.Second))
	if err := job.Fail("最后一次失败", now.Add(3*time.Second)); err != nil {
		t.Fatalf("失败处理报错: %v", err)
	}
	if job.Status != PurgeJobFailed {
		t.Fatalf("达上限应为 failed，实际 %s", job.Status)
	}
}

func TestPurgeJobRetryOnlyFailed(t *testing.T) {
	now := time.Now()
	job, _ := NewPurgeJob("ast_1", "pol_1", now, "key", 3, now)
	if err := job.Retry(now); err == nil {
		t.Fatal("pending 任务不应允许重试")
	}
}
