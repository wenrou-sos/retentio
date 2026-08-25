package domain

import (
	"fmt"
	"time"
)

// PurgeJobStatus 表示清除任务的生命周期状态。
type PurgeJobStatus string

const (
	PurgeJobPending   PurgeJobStatus = "pending"
	PurgeJobScheduled PurgeJobStatus = "scheduled"
	PurgeJobRunning   PurgeJobStatus = "running"
	PurgeJobCompleted PurgeJobStatus = "completed"
	PurgeJobFailed    PurgeJobStatus = "failed"
	PurgeJobCancelled PurgeJobStatus = "cancelled"
)

// IsTerminal 判断任务是否处于终态。
func (s PurgeJobStatus) IsTerminal() bool {
	return s == PurgeJobCompleted || s == PurgeJobFailed || s == PurgeJobCancelled
}

// IsActive 判断任务是否仍处于可调度/可执行的非终态。
func (s PurgeJobStatus) IsActive() bool {
	return s == PurgeJobPending || s == PurgeJobScheduled || s == PurgeJobRunning
}

// PurgeJob 表示一次针对单个资产的清除任务执行记录。
type PurgeJob struct {
	ID             PurgeJobID
	AssetID        AssetID
	PolicyID       PolicyID
	DueAt          time.Time
	Status         PurgeJobStatus
	Attempts       int
	MaxAttempts    int
	NextAttemptAt  time.Time
	LastError      string
	IdempotencyKey string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// NewPurgeJob 创建一个处于 pending 状态的清除任务。
func NewPurgeJob(assetID AssetID, policyID PolicyID, dueAt time.Time, idempotencyKey string, maxAttempts int, now time.Time) (*PurgeJob, error) {
	if assetID == "" {
		return nil, NewValidationError("清除任务必须关联资产")
	}
	if idempotencyKey == "" {
		return nil, NewValidationError("清除任务必须提供幂等键")
	}
	if maxAttempts < 1 {
		return nil, NewValidationError("最大尝试次数必须至少为 1")
	}
	return &PurgeJob{
		ID:             NewPurgeJobID(),
		AssetID:        assetID,
		PolicyID:       policyID,
		DueAt:          dueAt,
		Status:         PurgeJobPending,
		MaxAttempts:    maxAttempts,
		NextAttemptAt:  now,
		IdempotencyKey: idempotencyKey,
		CreatedAt:      now,
		UpdatedAt:      now,
	}, nil
}

// Schedule 将任务置为 scheduled，并设置下一次尝试时间。
func (j *PurgeJob) Schedule(at time.Time) error {
	if !j.Status.IsActive() {
		return NewConflictError(fmt.Sprintf("任务处于 %s，无法调度", j.Status))
	}
	j.Status = PurgeJobScheduled
	j.NextAttemptAt = at
	j.UpdatedAt = at
	return nil
}

// Claim 将任务置为 running，表示执行器已领取。
func (j *PurgeJob) Claim(now time.Time) error {
	if j.Status != PurgeJobScheduled {
		return NewConflictError(fmt.Sprintf("只有 scheduled 任务可以被领取，当前为 %s", j.Status))
	}
	if j.NextAttemptAt.After(now) {
		return NewConflictError("任务尚未到达执行时间")
	}
	j.Status = PurgeJobRunning
	j.Attempts++
	j.UpdatedAt = now
	return nil
}

// Complete 将任务置为 completed。
func (j *PurgeJob) Complete(now time.Time) error {
	if j.Status != PurgeJobRunning {
		return NewConflictError(fmt.Sprintf("只有 running 任务可以完成，当前为 %s", j.Status))
	}
	j.Status = PurgeJobCompleted
	j.LastError = ""
	j.UpdatedAt = now
	return nil
}

// Fail 记录一次失败。若未达到最大尝试次数，则计算退避时间并回到 scheduled，
// 否则进入 failed 终态。
func (j *PurgeJob) Fail(errMsg string, now time.Time) error {
	if j.Status != PurgeJobRunning {
		return NewConflictError(fmt.Sprintf("只有 running 任务可以失败，当前为 %s", j.Status))
	}
	j.LastError = errMsg
	if j.Attempts < j.MaxAttempts {
		j.Status = PurgeJobScheduled
		j.NextAttemptAt = now.Add(backoff(j.Attempts))
	} else {
		j.Status = PurgeJobFailed
	}
	j.UpdatedAt = now
	return nil
}

// Cancel 取消任务，通常因法定保留生效或资产已被清除。
func (j *PurgeJob) Cancel(now time.Time) error {
	if j.Status.IsTerminal() {
		return NewConflictError(fmt.Sprintf("终态任务不可取消，当前为 %s", j.Status))
	}
	j.Status = PurgeJobCancelled
	j.UpdatedAt = now
	return nil
}

// Retry 将失败的任务重置为 scheduled，用于人工重试。
func (j *PurgeJob) Retry(now time.Time) error {
	if j.Status != PurgeJobFailed {
		return NewConflictError(fmt.Sprintf("只有 failed 任务可以重试，当前为 %s", j.Status))
	}
	j.Status = PurgeJobScheduled
	j.Attempts = 0
	j.LastError = ""
	j.NextAttemptAt = now
	j.UpdatedAt = now
	return nil
}

// backoff 计算第 n 次失败后的重试退避时长，采用有上限的指数退避。
func backoff(attempts int) time.Duration {
	base := time.Second
	delay := base
	for i := 1; i < attempts; i++ {
		delay *= 2
		if delay > time.Minute {
			return time.Minute
		}
	}
	return delay
}
