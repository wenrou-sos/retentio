// Package httpapi 提供 JSON HTTP 接口的传输层实现。
package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"retentio/internal/domain"
)

// successEnvelope 包装成功响应。
type successEnvelope struct {
	Data any `json:"data"`
}

// errorBody 是错误响应的结构。
type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// errorEnvelope 包装错误响应。
type errorEnvelope struct {
	Error errorBody `json:"error"`
}

// writeJSON 写出 JSON 响应并设置内容类型。
func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// writeData 以统一信封写出成功数据。
func writeData(w http.ResponseWriter, status int, value any) {
	writeJSON(w, status, successEnvelope{Data: value})
}

// writeError 将领域错误映射为合适的 HTTP 状态码并写出。
func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	body := errorBody{Code: "internal_error", Message: "请求无法完成"}
	if de := domain.AsError(err); de != nil {
		body = errorBody{Code: de.Code, Message: de.Message}
		switch de.Kind {
		case domain.ErrInvalid:
			status = http.StatusBadRequest
		case domain.ErrNotFound:
			status = http.StatusNotFound
		case domain.ErrConflict:
			status = http.StatusConflict
		case domain.ErrForbidden:
			status = http.StatusForbidden
		case domain.ErrInternal:
			status = http.StatusInternalServerError
		}
	}
	writeJSON(w, status, errorEnvelope{Error: body})
}

// decodeJSON 解析 JSON 请求体，限制大小并拒绝未知字段。
func decodeJSON(w http.ResponseWriter, r *http.Request, limit int64, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return domain.NewValidationError("请求体过大")
		}
		if errors.Is(err, io.EOF) {
			return domain.NewValidationError("请求体不能为空")
		}
		return domain.NewValidationError("请求体不是合法 JSON")
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return domain.NewValidationError("请求体只能包含一个 JSON 值")
	}
	return nil
}

// parsePage 解析分页参数。
func parsePage(r *http.Request) (int, int, error) {
	limit := 100
	offset := 0
	var err error
	if value := r.URL.Query().Get("limit"); value != "" {
		limit, err = strconv.Atoi(value)
		if err != nil || limit <= 0 {
			return 0, 0, domain.NewValidationError("limit 必须为正整数")
		}
	}
	if value := r.URL.Query().Get("offset"); value != "" {
		offset, err = strconv.Atoi(value)
		if err != nil || offset < 0 {
			return 0, 0, domain.NewValidationError("offset 必须为非负整数")
		}
	}
	return limit, offset, nil
}

// actor 从请求头读取操作主体，缺省为 system。
func actor(r *http.Request) string {
	value := strings.TrimSpace(r.Header.Get("X-Actor"))
	if value == "" {
		return "system"
	}
	return value
}

// pathID 读取路径参数，为空时返回校验错误。
func pathID(r *http.Request, name string) (string, error) {
	value := strings.TrimSpace(r.PathValue(name))
	if value == "" {
		return "", domain.NewValidationError(name + " 路径参数缺失")
	}
	return value, nil
}
