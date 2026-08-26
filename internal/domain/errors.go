package domain

import (
	"errors"
	"fmt"
)

// ErrorKind 描述领域错误的类别，便于传输层映射到合适的 HTTP 状态码。
type ErrorKind string

const (
	ErrInvalid   ErrorKind = "invalid"
	ErrNotFound  ErrorKind = "not_found"
	ErrConflict  ErrorKind = "conflict"
	ErrForbidden ErrorKind = "forbidden"
	ErrInternal  ErrorKind = "internal"
)

// Error 是领域层返回的结构化错误，携带类别、错误码与人类可读的中文消息。
type Error struct {
	Kind    ErrorKind
	Code    string
	Message string
	Cause   error
}

// Error 实现 error 接口。
func (e *Error) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// Unwrap 使 errors.Is / errors.As 可以访问底层错误。
func (e *Error) Unwrap() error {
	return e.Cause
}

// NewValidationError 创建一个校验类错误。
func NewValidationError(msg string) *Error {
	return &Error{Kind: ErrInvalid, Code: "validation_error", Message: msg}
}

// NewNotFoundError 创建一个资源不存在错误。
func NewNotFoundError(msg string) *Error {
	return &Error{Kind: ErrNotFound, Code: "not_found", Message: msg}
}

// NewConflictError 创建一个乐观并发或状态冲突错误。
func NewConflictError(msg string) *Error {
	return &Error{Kind: ErrConflict, Code: "conflict", Message: msg}
}

// NewForbiddenError 创建一个业务规则禁止类错误。
func NewForbiddenError(msg string) *Error {
	return &Error{Kind: ErrForbidden, Code: "forbidden", Message: msg}
}

// NewInternalError 包装内部错误，避免向调用方泄漏实现细节。
func NewInternalError(msg string, cause error) *Error {
	return &Error{Kind: ErrInternal, Code: "internal_error", Message: msg, Cause: cause}
}

// AsError 将任意错误转换为领域错误；若输入已经是领域错误则原样返回，
// 否则包装为内部错误，避免向调用方泄漏底层实现细节。
func AsError(err error) *Error {
	if err == nil {
		return nil
	}
	var de *Error
	if errors.As(err, &de) {
		return de
	}
	return &Error{Kind: ErrInternal, Code: "internal_error", Message: "内部错误", Cause: err}
}

// IsKind 判断错误是否属于指定类别。
func IsKind(err error, kind ErrorKind) bool {
	var de *Error
	if errors.As(err, &de) {
		return de.Kind == kind
	}
	return false
}
