package service

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

// Reconciler 是后台循环，周期性地执行留存评估、任务调度与清除执行。
type Reconciler struct {
	retention        *RetentionService
	purge            *PurgeService
	scheduleInterval time.Duration
	executeInterval  time.Duration
	logger           *slog.Logger
}

// NewReconciler 构造后台循环。
func NewReconciler(retention *RetentionService, purge *PurgeService,
	scheduleInterval, executeInterval time.Duration, logger *slog.Logger) (*Reconciler, error) {
	if retention == nil || purge == nil {
		return nil, errors.New("后台循环依赖服务不能为空")
	}
	if scheduleInterval <= 0 || executeInterval <= 0 {
		return nil, errors.New("后台循环间隔必须为正数")
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Reconciler{
		retention:        retention,
		purge:            purge,
		scheduleInterval: scheduleInterval,
		executeInterval:  executeInterval,
		logger:           logger,
	}, nil
}

// RunScheduler 周期执行留存评估与任务调度，直到上下文取消。
func (r *Reconciler) RunScheduler(ctx context.Context) {
	ticker := time.NewTicker(r.scheduleInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.runEvaluation(ctx)
		}
	}
}

// RunExecutor 周期执行到期清除任务，直到上下文取消。
func (r *Reconciler) RunExecutor(ctx context.Context) {
	ticker := time.NewTicker(r.executeInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.runExecution(ctx)
		}
	}
}

// runEvaluation 执行一次评估与调度，记录结果或错误。
func (r *Reconciler) runEvaluation(ctx context.Context) {
	summary, err := r.retention.Evaluate(ctx, "system")
	if err != nil {
		r.logger.Warn("留存评估失败", "error", err)
		return
	}
	scheduled, err := r.retention.ScheduleDue(ctx)
	if err != nil {
		r.logger.Warn("任务调度失败", "error", err)
		return
	}
	r.logger.Info("留存评估完成",
		"evaluated", summary.Evaluated,
		"approved", summary.Approved,
		"scheduled", scheduled,
		"cancelled", summary.Cancelled)
}

// runExecution 执行一次清除循环，记录结果或错误。
func (r *Reconciler) runExecution(ctx context.Context) {
	summary, err := r.purge.Execute(ctx, "system")
	if err != nil {
		r.logger.Warn("清除执行失败", "error", err)
		return
	}
	r.logger.Info("清除执行完成",
		"processed", summary.Processed,
		"completed", summary.Completed,
		"failed", summary.Failed,
		"cancelled", summary.Cancelled)
}
