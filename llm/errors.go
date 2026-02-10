package llm

import (
	"fmt"
	"time"
)

type ErrorCode string

const (
	ErrInvalidArgs      ErrorCode = "INVALID_ARGS"      // Bad input from LLM
	ErrNotFound         ErrorCode = "NOT_FOUND"         // Resource doesn't exist
	ErrPermissionDenied ErrorCode = "PERMISSION_DENIED" // Access denied
	ErrTransient        ErrorCode = "TRANSIENT"         // Temporary failure, retry may help
	ErrPrecondition     ErrorCode = "PRECONDITION"      // Something must happen first
	ErrInternal         ErrorCode = "INTERNAL"          // Unexpected tool failure
)

type ToolError struct {
	Code      ErrorCode
	Message   string
	Retryable bool
	Hint      string // LLM-friendly recovery suggestion
}

func (e *ToolError) Error() string {
	return e.Message
}

func NewToolError(code ErrorCode, message string) *ToolError {
	return &ToolError{
		Code:      code,
		Message:   message,
		Retryable: code == ErrTransient,
	}
}

func (e *ToolError) WithHint(hint string) *ToolError {
	e.Hint = hint
	return e
}

func (e *ToolError) WithRetryable(retryable bool) *ToolError {
	e.Retryable = retryable
	return e
}

func ErrInvalidArgsf(format string, args ...any) *ToolError {
	return &ToolError{
		Code:      ErrInvalidArgs,
		Message:   fmt.Sprintf(format, args...),
		Retryable: false,
	}
}

func ErrNotFoundf(format string, args ...any) *ToolError {
	return &ToolError{
		Code:      ErrNotFound,
		Message:   fmt.Sprintf(format, args...),
		Retryable: false,
	}
}

func ErrPermissionDeniedf(format string, args ...any) *ToolError {
	return &ToolError{
		Code:      ErrPermissionDenied,
		Message:   fmt.Sprintf(format, args...),
		Retryable: false,
	}
}

func ErrTransientf(format string, args ...any) *ToolError {
	return &ToolError{
		Code:      ErrTransient,
		Message:   fmt.Sprintf(format, args...),
		Retryable: true,
	}
}

func ErrPreconditionf(format string, args ...any) *ToolError {
	return &ToolError{
		Code:      ErrPrecondition,
		Message:   fmt.Sprintf(format, args...),
		Retryable: false,
	}
}

func ErrInternalf(format string, args ...any) *ToolError {
	return &ToolError{
		Code:      ErrInternal,
		Message:   fmt.Sprintf(format, args...),
		Retryable: false,
	}
}

type ProviderErrorCode string

const (
	ErrRateLimited ProviderErrorCode = "RATE_LIMITED"    // 429 Too Many Requests
	ErrAuthFailed  ProviderErrorCode = "AUTH_FAILED"     // 401/403 Authentication errors
	ErrServerError ProviderErrorCode = "SERVER_ERROR"    // 5xx Server errors
	ErrNetwork     ProviderErrorCode = "NETWORK"         // Connection/timeout errors
	ErrInvalidReq  ProviderErrorCode = "INVALID_REQUEST" // 400 Bad Request
)

type ProviderError struct {
	Code       ProviderErrorCode
	Message    string
	Retryable  bool
	RetryAfter time.Duration // Suggested wait time before retry (for rate limits)
}

func (e *ProviderError) Error() string {
	return e.Message
}

func NewProviderError(code ProviderErrorCode, message string) *ProviderError {
	retryable := code == ErrRateLimited || code == ErrServerError || code == ErrNetwork
	return &ProviderError{
		Code:      code,
		Message:   message,
		Retryable: retryable,
	}
}

func (e *ProviderError) WithRetryAfter(d time.Duration) *ProviderError {
	e.RetryAfter = d
	return e
}

type ToolResult struct {
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
	Data    any    `json:"data,omitempty"`
}

func Success(message string) ToolResult {
	return ToolResult{Status: "success", Message: message}
}

func Successf(format string, args ...any) ToolResult {
	return ToolResult{Status: "success", Message: fmt.Sprintf(format, args...)}
}

func SuccessWithData(data any) ToolResult {
	return ToolResult{Status: "success", Data: data}
}

func SuccessWithDataAndMessage(message string, data any) ToolResult {
	return ToolResult{Status: "success", Message: message, Data: data}
}
