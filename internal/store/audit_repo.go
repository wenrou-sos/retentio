package store

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"retentio/internal/domain"
)

// AuditFilter 是审计事件列表查询的过滤条件。
type AuditFilter struct {
	Action     domain.AuditAction
	TargetType string
	TargetID   string
	Since      *time.Time
	Limit      int
	Offset     int
}

// AppendAudit 追加一条审计事件。
func (s *Store) AppendAudit(ctx context.Context, event domain.AuditEvent) error {
	details, err := encodeDetails(event.Details)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
INSERT INTO audit_events(id, action, subject, target_type, target_id, details, at)
VALUES(?, ?, ?, ?, ?, ?, ?)`,
		event.ID, event.Action, event.Subject, event.TargetType, event.TargetID,
		details, encodeTime(event.At),
	)
	return translateConstraint(err, "写入审计事件失败", "审计事件标识已存在")
}

// ListAudit 分页查询审计事件，支持按动作、目标与起始时间过滤。
func (s *Store) ListAudit(ctx context.Context, filter AuditFilter) ([]domain.AuditEvent, error) {
	limit := normalizeLimit(filter.Limit, 100, 500)
	offset := maxInt(filter.Offset, 0)
	query := `SELECT id, action, subject, target_type, target_id, details, at FROM audit_events`
	clauses := make([]string, 0, 4)
	args := make([]any, 0, 6)
	if filter.Action != "" {
		clauses = append(clauses, "action = ?")
		args = append(args, filter.Action)
	}
	if filter.TargetType != "" {
		clauses = append(clauses, "target_type = ?")
		args = append(args, filter.TargetType)
	}
	if filter.TargetID != "" {
		clauses = append(clauses, "target_id = ?")
		args = append(args, filter.TargetID)
	}
	if filter.Since != nil {
		clauses = append(clauses, "at >= ?")
		args = append(args, encodeTime(*filter.Since))
	}
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY at DESC, id ASC LIMIT ? OFFSET ?"
	args = append(args, limit, offset)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, domain.NewInternalError("查询审计事件失败", err)
	}
	defer rows.Close()
	events := make([]domain.AuditEvent, 0)
	for rows.Next() {
		event, err := scanAuditEvent(rows)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, domain.NewInternalError("遍历审计事件失败", err)
	}
	return events, nil
}

// scanAuditEvent 扫描单行审计事件。
func scanAuditEvent(row scanner) (domain.AuditEvent, error) {
	var event domain.AuditEvent
	var details, at string
	if err := row.Scan(&event.ID, &event.Action, &event.Subject, &event.TargetType,
		&event.TargetID, &details, &at); err != nil {
		if err == sql.ErrNoRows {
			return domain.AuditEvent{}, domain.NewNotFoundError("审计事件不存在")
		}
		return domain.AuditEvent{}, domain.NewInternalError("扫描审计事件失败", err)
	}
	var err error
	if event.Details, err = decodeDetails(details); err != nil {
		return domain.AuditEvent{}, err
	}
	if event.At, err = parseTime(at); err != nil {
		return domain.AuditEvent{}, err
	}
	return event, nil
}
