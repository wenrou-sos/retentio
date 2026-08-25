package domain

import "time"

// AuditAction 是审计事件的动作标识，使用点分命名区分资源与操作。
type AuditAction string

const (
	ActionAssetCreated   AuditAction = "asset.created"
	ActionAssetUpdated   AuditAction = "asset.updated"
	ActionPolicyCreated  AuditAction = "policy.created"
	ActionPolicyDisabled AuditAction = "policy.disabled"
	ActionHoldPlaced     AuditAction = "hold.placed"
	ActionHoldReleased   AuditAction = "hold.released"
	ActionEvaluationRun  AuditAction = "evaluation.run"
	ActionPurgeScheduled AuditAction = "purge.scheduled"
	ActionPurgeCompleted AuditAction = "purge.completed"
	ActionPurgeFailed    AuditAction = "purge.failed"
	ActionPurgeCancelled AuditAction = "purge.cancelled"
	ActionPurgeRetried   AuditAction = "purge.retried"
)

// AuditEvent 记录一次对系统状态有影响的操作，用于合规举证与问题排查。
type AuditEvent struct {
	ID         AuditEventID
	Action     AuditAction
	Subject    string
	TargetType string
	TargetID   string
	Details    map[string]string
	At         time.Time
}

// NewAuditEvent 创建一个审计事件。
func NewAuditEvent(action AuditAction, subject, targetType, targetID string, details map[string]string, now time.Time) *AuditEvent {
	return &AuditEvent{
		ID:         NewAuditEventID(),
		Action:     action,
		Subject:    subject,
		TargetType: targetType,
		TargetID:   targetID,
		Details:    details,
		At:         now,
	}
}
