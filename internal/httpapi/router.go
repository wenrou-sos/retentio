package httpapi

import (
	"log/slog"
	"net/http"

	"retentio/internal/domain"
	"retentio/internal/service"
	"retentio/internal/store"
)

// maxBodyBytes 是请求体的最大字节数，防止恶意大请求耗尽内存。
const maxBodyBytes = 1 << 20

// Handlers 汇总所有 HTTP 处理器所需的依赖。
type Handlers struct {
	Repository store.Repository
	Assets     *service.AssetService
	Policies   *service.PolicyService
	Holds      *service.HoldService
	Retention  *service.RetentionService
	Purge      *service.PurgeService
	Audit      *service.AuditService
	Logger     *slog.Logger
}

// NewRouter 构建应用路由，并应用日志与恢复中间件。
func NewRouter(h Handlers) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeData(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if err := h.Repository.Ping(r.Context()); err != nil {
			writeError(w, domain.NewInternalError("数据库不可用", err))
			return
		}
		writeData(w, http.StatusOK, map[string]string{"status": "ready"})
	})

	assets := assetHandler{service: h.Assets, maxBodyBytes: maxBodyBytes}
	mux.HandleFunc("GET /api/v1/assets", assets.list)
	mux.HandleFunc("POST /api/v1/assets", assets.create)
	mux.HandleFunc("GET /api/v1/assets/{id}", assets.get)
	mux.HandleFunc("PUT /api/v1/assets/{id}", assets.update)

	policies := policyHandler{service: h.Policies, maxBodyBytes: maxBodyBytes}
	mux.HandleFunc("GET /api/v1/policies", policies.list)
	mux.HandleFunc("POST /api/v1/policies", policies.create)
	mux.HandleFunc("GET /api/v1/policies/{id}", policies.get)
	mux.HandleFunc("POST /api/v1/policies/{id}/disable", policies.disable)

	holds := holdHandler{service: h.Holds, maxBodyBytes: maxBodyBytes}
	mux.HandleFunc("GET /api/v1/legal-holds", holds.list)
	mux.HandleFunc("POST /api/v1/legal-holds", holds.place)
	mux.HandleFunc("POST /api/v1/legal-holds/{id}/release", holds.release)

	retention := retentionHandler{
		retention:    h.Retention,
		purge:        h.Purge,
		maxBodyBytes: maxBodyBytes,
	}
	mux.HandleFunc("POST /api/v1/evaluations", retention.evaluate)
	mux.HandleFunc("GET /api/v1/purge-jobs", retention.listJobs)
	mux.HandleFunc("POST /api/v1/purge-jobs/{id}/retry", retention.retry)

	audit := auditHandler{service: h.Audit}
	mux.HandleFunc("GET /api/v1/audit", audit.list)

	return withMiddleware(mux, h.Logger)
}
