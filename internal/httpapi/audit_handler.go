package httpapi

import (
	"net/http"
	"time"

	"retentio/internal/domain"
	"retentio/internal/service"
	"retentio/internal/store"
)

// auditHandler 处理审计事件的查询请求。
type auditHandler struct {
	service *service.AuditService
}

// list 查询审计事件。
func (h auditHandler) list(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := parsePage(r)
	if err != nil {
		writeError(w, err)
		return
	}
	filter := store.AuditFilter{}
	if raw := r.URL.Query().Get("action"); raw != "" {
		filter.Action = domain.AuditAction(raw)
	}
	if raw := r.URL.Query().Get("target_type"); raw != "" {
		filter.TargetType = raw
	}
	if raw := r.URL.Query().Get("target_id"); raw != "" {
		filter.TargetID = raw
	}
	if raw := r.URL.Query().Get("since"); raw != "" {
		since, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			writeError(w, domain.NewValidationError("since 必须为 RFC3339 时间"))
			return
		}
		filter.Since = &since
	}
	events, err := h.service.List(r.Context(), filter, service.Page{Limit: limit, Offset: offset})
	if err != nil {
		writeError(w, err)
		return
	}
	writeData(w, http.StatusOK, events)
}
