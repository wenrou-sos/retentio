package httpapi

import (
	"net/http"

	"retentio/internal/domain"
	"retentio/internal/service"
	"retentio/internal/store"
)

// assetHandler 处理数据资产相关的 HTTP 请求。
type assetHandler struct {
	service      *service.AssetService
	maxBodyBytes int64
}

// createAssetRequest 是登记资产的请求体。
type createAssetRequest struct {
	Name           string   `json:"name"`
	Classification string   `json:"classification"`
	Tags           []string `json:"tags"`
	Owner          string   `json:"owner"`
}

// collection 处理 /assets 集合端点。
func (h assetHandler) collection(w http.ResponseWriter, r *http.Request) {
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

// create 登记一条资产。
func (h assetHandler) create(w http.ResponseWriter, r *http.Request) {
	var request createAssetRequest
	if err := decodeJSON(w, r, h.maxBodyBytes, &request); err != nil {
		writeError(w, err)
		return
	}
	classification, err := domain.ParseClassification(request.Classification)
	if err != nil {
		writeError(w, err)
		return
	}
	asset, err := h.service.Create(r.Context(), service.CreateAssetInput{
		Name:           request.Name,
		Classification: classification,
		Tags:           request.Tags,
		Owner:          request.Owner,
		Actor:          actor(r),
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeData(w, http.StatusCreated, asset)
}

// list 分页查询资产。
func (h assetHandler) list(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := parsePage(r)
	if err != nil {
		writeError(w, err)
		return
	}
	filter := store.AssetFilter{}
	if raw := r.URL.Query().Get("classification"); raw != "" {
		classification, err := domain.ParseClassification(raw)
		if err != nil {
			writeError(w, err)
			return
		}
		filter.Classification = &classification
	}
	if raw := r.URL.Query().Get("status"); raw != "" {
		status := domain.AssetStatus(raw)
		if !status.IsValid() {
			writeError(w, domain.NewValidationError("非法的资产状态过滤条件"))
			return
		}
		filter.Status = status
	}
	assets, err := h.service.List(r.Context(), filter, service.Page{Limit: limit, Offset: offset})
	if err != nil {
		writeError(w, err)
		return
	}
	writeData(w, http.StatusOK, assets)
}

// get 按标识查询资产。
func (h assetHandler) get(w http.ResponseWriter, r *http.Request) {
	raw, err := pathID(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	id, err := domain.ParseAssetID(raw)
	if err != nil {
		writeError(w, err)
		return
	}
	asset, err := h.service.Get(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeData(w, http.StatusOK, asset)
}

// update 修改资产。
func (h assetHandler) update(w http.ResponseWriter, r *http.Request) {
	raw, err := pathID(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	id, err := domain.ParseAssetID(raw)
	if err != nil {
		writeError(w, err)
		return
	}
	var request createAssetRequest
	if err := decodeJSON(w, r, h.maxBodyBytes, &request); err != nil {
		writeError(w, err)
		return
	}
	classification, err := domain.ParseClassification(request.Classification)
	if err != nil {
		writeError(w, err)
		return
	}
	asset, err := h.service.Update(r.Context(), id, service.UpdateAssetInput{
		Name:           request.Name,
		Classification: classification,
		Tags:           request.Tags,
		Owner:          request.Owner,
		Actor:          actor(r),
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeData(w, http.StatusOK, asset)
}
