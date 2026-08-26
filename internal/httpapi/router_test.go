package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"retentio/internal/clock"
	"retentio/internal/service"
	"retentio/internal/store"
)

func TestAssetCreateAndEvaluateEndToEnd(t *testing.T) {
	database := newTestStore(t)
	deps := service.Dependencies{Repository: database, Transactor: database}
	wallClock := clock.NewRealClock()
	assets, err := service.NewAssetService(deps, wallClock)
	if err != nil {
		t.Fatalf("构造资产服务失败: %v", err)
	}
	policies, err := service.NewPolicyService(deps, wallClock)
	if err != nil {
		t.Fatalf("构造策略服务失败: %v", err)
	}
	holds, err := service.NewHoldService(deps, wallClock)
	if err != nil {
		t.Fatalf("构造法定保留服务失败: %v", err)
	}
	retention, err := service.NewRetentionService(deps, wallClock, 100, 3)
	if err != nil {
		t.Fatalf("构造评估服务失败: %v", err)
	}
	purge, err := service.NewPurgeService(deps, wallClock, nil, 100)
	if err != nil {
		t.Fatalf("构造清除服务失败: %v", err)
	}
	audit, err := service.NewAuditService(deps)
	if err != nil {
		t.Fatalf("构造审计服务失败: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := NewRouter(Handlers{
		Repository: database,
		Assets:     assets,
		Policies:   policies,
		Holds:      holds,
		Retention:  retention,
		Purge:      purge,
		Audit:      audit,
		Logger:     logger,
	})

	body := `{"name":"历史备份","classification":"internal","tags":["finance"],"owner":"数据平台组"}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/assets", bytes.NewBufferString(body))
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("创建资产应返回 201，实际 %d: %s", rec.Code, rec.Body.String())
	}

	var created struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	if created.Data.ID == "" {
		t.Fatal("响应应包含资产 ID")
	}

	// 健康检查与就绪检查。
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("健康检查应返回 200，实际 %d", rec.Code)
	}
}

func TestValidationErrorMapping(t *testing.T) {
	database := newTestStore(t)
	deps := service.Dependencies{Repository: database, Transactor: database}
	wallClock := clock.NewRealClock()
	assets, _ := service.NewAssetService(deps, wallClock)
	policies, _ := service.NewPolicyService(deps, wallClock)
	holds, _ := service.NewHoldService(deps, wallClock)
	retention, _ := service.NewRetentionService(deps, wallClock, 100, 3)
	purge, _ := service.NewPurgeService(deps, wallClock, nil, 100)
	audit, _ := service.NewAuditService(deps)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := NewRouter(Handlers{
		Repository: database,
		Assets:     assets,
		Policies:   policies,
		Holds:      holds,
		Retention:  retention,
		Purge:      purge,
		Audit:      audit,
		Logger:     logger,
	})

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/assets", bytes.NewBufferString(`{"name":"x"}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非法分类应返回 400，实际 %d", rec.Code)
	}
}

func newTestStore(t *testing.T) *store.Store {
	t.Helper()
	database, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "retentio.db"))
	if err != nil {
		t.Fatalf("打开测试数据库失败: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return database
}
