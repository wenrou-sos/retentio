package service

import (
	"context"

	"retentio/internal/domain"
	"retentio/internal/store"
)

// AuditService 提供审计事件的只读查询。
type AuditService struct {
	repo store.Repository
}

// NewAuditService 构造审计查询服务。
func NewAuditService(deps Dependencies) (*AuditService, error) {
	if err := deps.validate(); err != nil {
		return nil, err
	}
	return &AuditService{repo: deps.Repository}, nil
}

// List 分页查询审计事件。
func (s *AuditService) List(ctx context.Context, filter store.AuditFilter, page Page) ([]domain.AuditEvent, error) {
	page = page.normalized(500)
	filter.Limit = page.Limit
	filter.Offset = page.Offset
	return s.repo.ListAudit(ctx, filter)
}
