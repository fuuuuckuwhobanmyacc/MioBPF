// Package errs defines typed CLI errors carrying machine-readable codes.
package errs

import "fmt"

type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Exit    int    `json:"-"`
}

func (e *Error) Error() string { return e.Message }

func New(code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...), Exit: 1}
}

func Wrap(code string, err error, format string, args ...any) *Error {
	msg := fmt.Sprintf(format, args...)
	if err != nil {
		if msg != "" {
			msg += ": " + err.Error()
		} else {
			msg = err.Error()
		}
	}
	return &Error{Code: code, Message: msg, Exit: 1}
}

const (
	CodeUsage             = "usage"
	CodeNotFound          = "not_found"
	CodeNodesIndexMissing = "nodes_index_missing"
	CodeConflict          = "revision_conflict"
	CodeValidate          = "validation_failed"
	CodeFetch             = "fetch_failed"
	CodeCorrupt           = "corrupt_data"
	CodeUnsupported       = "unsupported"
	CodeInternal          = "internal_error"
	CodeAPI               = "api_error"
)
