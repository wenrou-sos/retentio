package httpapi

import (
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"retentio/internal/domain"
)

// withMiddleware 依次应用中间件。
func withMiddleware(next http.Handler, logger *slog.Logger) http.Handler {
	return recoverMiddleware(loggingMiddleware(next, logger))
}

// loggingMiddleware 记录每个请求的方法、路径、状态码与耗时。
func loggingMiddleware(next http.Handler, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)
		logger.Info("http_request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", recorder.status,
			"duration", time.Since(start).String())
	})
}

// recoverMiddleware 捕获处理器 panic，避免单个请求拖垮整个服务。
func recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				writeError(w, domain.NewInternalError("处理请求时发生内部错误",
					fmt.Errorf("panic: %v", recovered)))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// statusRecorder 记录响应状态码。
type statusRecorder struct {
	http.ResponseWriter
	status int
}

// WriteHeader 记录状态码后透传。
func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}
