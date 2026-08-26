package httpapi

import (
	"net/http"

	"retentio/internal/domain"
	"retentio/internal/service"
	"retentio/internal/store"
)

// policyHandler 处理留存策略相关的 HTTP 请求。
type policyHandler struct {
	service      *service.PolicyService
	maxBodyBytes int64
}

// createPolicyRequest 是创建策略的请求体。
type createPolicyRequest struct {
	Name           string   `json:"name"`
	Classification *string  `json:"classification,omitempty"`
	Tags           []string `json:"tags"`
	Retention      string   `json:"retention"`
	Basis          string   `json:"basis"`
	Priority       int      `json:"priority"`
	Default        bool     `json:"default"`
}

// collection 处理 /policies 集合端点。
func (h policyHandler) collection(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h.list(w, r)
	case http.MethodPost:
		h.create(w, r)
	default:
		w.Header().Set("Allow", "GET, POST")
		writeError(w, domain.NewValidationError("方法不允许"))
	}
}

// create 创建一条策略。
func (h policyHandler) create(w http.ResponseWriter, r *http.Request) {
	var request createPolicyRequest
	if err := decodeJSON(w, r, h.maxBodyBytes, &request); err != nil {
		writeError(w, err)
		return
	}
	input, err := policyInputFromRequest(request)
	if err != nil {
		writeError(w, err)
		return
	}
	policy, err := h.service.Create(r.Context(), input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeData(w, http.StatusCreated, policy)
}

// list 分页查询策略。
func (h policyHandler) list(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := parsePage(r)
	if err != nil {
		writeError(w, err)
		return
	}
	filter := store.PolicyFilter{}
	if raw := r.URL.Query().Get("status"); raw != "" {
		status := domain.PolicyStatus(raw)
		if status != domain.PolicyStatusActive && status != domain.PolicyStatusDisabled {
			writeError(w, domain.NewValidationError("非法的策略状态过滤条件"))
			return
		}
		filter.Status = status
	}
	policies, err := h.service.List(r.Context(), filter, service.Page{Limit: limit, Offset: offset})
	if err != nil {
		writeError(w, err)
		return
	}
	writeData(w, http.StatusOK, policies)
}

// get 按标识查询策略。
func (h policyHandler) get(w http.ResponseWriter, r *http.Request) {
	raw, err := pathID(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	id, err := domain.ParsePolicyID(raw)
	if err != nil {
		writeError(w, err)
		return
	}
	policy, err := h.service.Get(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeData(w, http.StatusOK, policy)
}

// disable 禁用策略。
func (h policyHandler) disable(w http.ResponseWriter, r *http.Request) {
	raw, err := pathID(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	id, err := domain.ParsePolicyID(raw)
	if err != nil {
		writeError(w, err)
		return
	}
	policy, err := h.service.Disable(r.Context(), id, actor(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeData(w, http.StatusOK, policy)
}

// policyInputFromRequest 将请求体转换为服务层输入。
func policyInputFromRequest(request createPolicyRequest) (service.CreatePolicyInput, error) {
	retention, err := domain.ParseRetentionDuration(request.Retention)
	if err != nil {
		return service.CreatePolicyInput{}, err
	}
	basis := domain.RetentionBasis(request.Basis)
	if !basis.IsValid() {
		return service.CreatePolicyInput{}, domain.NewValidationError("非法的起算基准")
	}
	input := service.CreatePolicyInput{
		Name:      request.Name,
		Tags:      request.Tags,
		Retention: retention,
		Basis:     basis,
		Priority:  request.Priority,
		Default:   request.Default,
	}
	if request.Classification != nil {
		classification, err := domain.ParseClassification(*request.Classification)
		if err != nil {
			return service.CreatePolicyInput{}, err
		}
		input.Classification = &classification
	}
	return input, nil
}
