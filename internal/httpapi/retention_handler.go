package httpapi

import (
	"net/http"

	"retentio/internal/domain"
	"retentio/internal/service"
	"retentio/internal/store"
)

// retentionHandler 处理留存评估与清除任务的 HTTP 请求。
type retentionHandler struct {
	retention    *service.RetentionService
	purge        *service.PurgeService
	maxBodyBytes int64
}

// evaluate 触发一次留存评估。
func (h retentionHandler) evaluate(w http.ResponseWriter, r *http.Request) {
	summary, err := h.retention.Evaluate(r.Context(), actor(r))
	if err != nil {
		writeError(w, err)
		return
	}
	if scheduled, err := h.retention.ScheduleDue(r.Context()); err == nil {
		summary.Scheduled = scheduled
	}
	writeData(w, http.StatusOK, summary)
}

// listJobs 分页查询清除任务。
func (h retentionHandler) listJobs(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := parsePage(r)
	if err != nil {
		writeError(w, err)
		return
	}
	filter := store.PurgeJobFilter{}
	if raw := r.URL.Query().Get("status"); raw != "" {
		status := domain.PurgeJobStatus(raw)
		if !status.IsActive() && !status.IsTerminal() {
			writeError(w, domain.NewValidationError("非法的清除任务状态过滤条件"))
			return
		}
		filter.Status = status
	}
	if raw := r.URL.Query().Get("asset_id"); raw != "" {
		filter.AssetID = domain.AssetID(raw)
	}
	jobs, err := h.purge.List(r.Context(), filter, service.Page{Limit: limit, Offset: offset})
	if err != nil {
		writeError(w, err)
		return
	}
	writeData(w, http.StatusOK, jobs)
}

// retry 人工重试失败任务。
func (h retentionHandler) retry(w http.ResponseWriter, r *http.Request) {
	raw, err := pathID(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	id, err := domain.ParsePurgeJobID(raw)
	if err != nil {
		writeError(w, err)
		return
	}
	job, err := h.purge.Retry(r.Context(), id, actor(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeData(w, http.StatusOK, job)
}
