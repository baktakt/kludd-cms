package cms

import "fmt"

// Error is a typed service error mapped to HTTP status codes by the API layer.
type Error struct {
	Code    string
	Message string
	Status  int
}

func (e *Error) Error() string { return e.Message }

func errNotFound(kind, id string) *Error {
	return &Error{Code: "NotFound", Message: fmt.Sprintf("%s %q not found", kind, id), Status: 404}
}

func errConflict(msg string) *Error {
	return &Error{Code: "Conflict", Message: msg, Status: 409}
}

func errInvalid(msg string) *Error {
	return &Error{Code: "InvalidEntry", Message: msg, Status: 422}
}

func errBadRequest(msg string) *Error {
	return &Error{Code: "BadRequest", Message: msg, Status: 400}
}

func errVersion(msg string) *Error {
	return &Error{Code: "VersionMismatch", Message: msg, Status: 409}
}
