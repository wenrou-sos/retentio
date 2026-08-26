package httpapi

import (
	"net/http"

	"retentio/internal/domain"
	"retentio/internal/service"
	"retentio/internal/store"
)

// holdHandler 处理法定保留相关的 HTTP 请求。
type holdHandler struct {
	service      *service.HoldService
	maxBodyBytes int64
}

// placeHoldRequest 是创建法定保留的请求体。
type placeHoldRequest struct {
	Name           string   `json:"name"`
	Classification *string  `json:"classification,omitempty"`
	Tags           []string `json:"tags"`
	Reason         string   `json:"reason"`
}

// collection 处理 /legal-holds 集合端点。
func (h holdHandler) collection(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h.list(w, r)
	case http.MethodPost:
		h.place(w, r)
	default:
		w.Header().Set("Allow", "GET, POST")
		writeError(w, domain.NewValidationError("方法不允许"))
	}
}

// place 创建一条法定保留。
func (h holdHandler) place(w http.ResponseWriter, r *http.Request) {
	var request placeHoldRequest
	if err := decodeJSON(w, r, h.maxBodyBytes, &request); err != nil {
		writeError(w, err)
		return
	}
	input := service.PlaceHoldInput{
		Name:   request.Name,
		Tags:   request.Tags,
		Reason: request.Reason,
		Actor:  actor(r),
	}
	if request.Classification != nil {
		classification, err := domain.ParseClassification(*request.Classification)
		if err != nil {
			writeError(w, err)
			return
		}
		input.Classification = &classification
	}
	hold, err := h.service.Place(r.Context(), input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeData(w, http.StatusCreated, hold)
}

// list 分页查询法定保留。
func (h holdHandler) list(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := parsePage(r)
	if err != nil {
		writeError(w, err)
		return
	}
	filter := store.HoldFilter{}
	if raw := r.URL.Query().Get("status"); raw != "" {
		status := domain.HoldStatus(raw)
		if status != domain.HoldStatusActive && status != domain.HoldStatusReleased {
			writeError(w, domain.NewValidationError("非法的法定保留状态过滤条件"))
			return
		}
		filter.Status = status
	}
	holds, err := h.service.List(r.Context(), filter, service.Page{Limit: limit, Offset: offset})
	if err != nil {
		writeError(w, err)
		return
	}
	writeData(w, http.StatusOK, holds)
}

// release 释放一条法定保留。
func (h holdHandler) release(w http.ResponseWriter, r *http.Request) {
	raw, err := pathID(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	id, err := domain.ParseHoldID(raw)
	if err != nil {
		writeError(w, err)
		return
	}
	hold, err := h.service.Release(r.Context(), id, actor(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeData(w, http.StatusOK, hold)
}
