package domain

const (
	ErrorCodeInvalidRequest     = "invalid_request"
	ErrorCodeInvalidCredentials = "invalid_credentials"
	ErrorCodeUnauthorized       = "unauthorized"
	ErrorCodeForbidden          = "forbidden"
	ErrorCodeNotFound           = "not_found"
	ErrorCodeVersionConflict    = "version_conflict"
	ErrorCodeInternalError      = "internal_error"
	ErrorCodeUsernameTaken      = "username_taken"
)

type ErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}
