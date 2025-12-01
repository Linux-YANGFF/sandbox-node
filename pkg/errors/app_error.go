package errors

import "net/http"

// AppError 自定义应用错误
type AppError struct {
	HTTPStatus int
	Code       string
	Message    string
	Detail     string
}

func (e *AppError) Error() string {
	return e.Message
}

// New 创建新错误
func New(status int, code, message string) *AppError {
	return &AppError{
		HTTPStatus: status,
		Code:       code,
		Message:    message,
	}
}

// 预定义错误
var (
	ErrNotFound = &AppError{
		HTTPStatus: http.StatusNotFound,
		Code:       "RESOURCE_NOT_FOUND",
		Message:    "Resource not found",
	}
	ErrInvalidParams = &AppError{
		HTTPStatus: http.StatusBadRequest,
		Code:       "INVALID_PARAMS",
		Message:    "Invalid parameters",
	}
	ErrUnauthorized = &AppError{
		HTTPStatus: http.StatusUnauthorized,
		Code:       "UNAUTHORIZED",
		Message:    "Unauthorized",
	}
	ErrInternal = &AppError{
		HTTPStatus: http.StatusInternalServerError,
		Code:       "INTERNAL_ERROR",
		Message:    "Internal server error",
	}
)
