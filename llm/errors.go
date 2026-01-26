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

type Args map[string]any

func (a Args) String(key string) (string, error) {
	v, ok := a[key]
	if !ok {
		return "", ErrInvalidArgsf("%s is required", key)
	}
	s, ok := v.(string)
	if !ok {
		return "", ErrInvalidArgsf("%s must be a string", key)
	}
	return s, nil
}

func (a Args) StringOr(key string, defaultVal string) string {
	v, ok := a[key]
	if !ok {
		return defaultVal
	}
	s, ok := v.(string)
	if !ok {
		return defaultVal
	}
	return s
}

func (a Args) Int(key string) (int, error) {
	v, ok := a[key]
	if !ok {
		return 0, ErrInvalidArgsf("%s is required", key)
	}
	switch n := v.(type) {
	case int:
		return n, nil
	case float64:
		return int(n), nil
	case int64:
		return int(n), nil
	default:
		return 0, ErrInvalidArgsf("%s must be an integer", key)
	}
}

func (a Args) IntOr(key string, defaultVal int) int {
	v, ok := a[key]
	if !ok {
		return defaultVal
	}
	switch n := v.(type) {
	case int:
		return n
	case float64:
		return int(n)
	case int64:
		return int(n)
	default:
		return defaultVal
	}
}

func (a Args) Float(key string) (float64, error) {
	v, ok := a[key]
	if !ok {
		return 0, ErrInvalidArgsf("%s is required", key)
	}
	switch n := v.(type) {
	case float64:
		return n, nil
	case int:
		return float64(n), nil
	case int64:
		return float64(n), nil
	default:
		return 0, ErrInvalidArgsf("%s must be a number", key)
	}
}

func (a Args) FloatOr(key string, defaultVal float64) float64 {
	v, ok := a[key]
	if !ok {
		return defaultVal
	}
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	default:
		return defaultVal
	}
}

func (a Args) Bool(key string) (bool, error) {
	v, ok := a[key]
	if !ok {
		return false, ErrInvalidArgsf("%s is required", key)
	}
	b, ok := v.(bool)
	if !ok {
		return false, ErrInvalidArgsf("%s must be a boolean", key)
	}
	return b, nil
}

func (a Args) BoolOr(key string, defaultVal bool) bool {
	v, ok := a[key]
	if !ok {
		return defaultVal
	}
	b, ok := v.(bool)
	if !ok {
		return defaultVal
	}
	return b
}

func (a Args) StringSlice(key string) ([]string, error) {
	v, ok := a[key]
	if !ok {
		return nil, ErrInvalidArgsf("%s is required", key)
	}
	slice, ok := v.([]any)
	if !ok {
		return nil, ErrInvalidArgsf("%s must be an array", key)
	}
	result := make([]string, len(slice))
	for i, item := range slice {
		s, ok := item.(string)
		if !ok {
			return nil, ErrInvalidArgsf("%s[%d] must be a string", key, i)
		}
		result[i] = s
	}
	return result, nil
}

func (a Args) StringSliceOr(key string, defaultVal []string) []string {
	result, err := a.StringSlice(key)
	if err != nil {
		return defaultVal
	}
	return result
}

func (a Args) Map(key string) (Args, error) {
	v, ok := a[key]
	if !ok {
		return nil, ErrInvalidArgsf("%s is required", key)
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, ErrInvalidArgsf("%s must be an object", key)
	}
	return Args(m), nil
}

func (a Args) MapOr(key string) Args {
	v, ok := a[key]
	if !ok {
		return Args{}
	}
	m, ok := v.(map[string]any)
	if !ok {
		return Args{}
	}
	return Args(m)
}

func (a Args) Has(key string) bool {
	_, ok := a[key]
	return ok
}
