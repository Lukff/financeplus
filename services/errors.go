package services

import (
	"encoding/json"
	"log/slog"

	"financeplus/internal/errs"
)

// CodeInternal is sent for any error that is not a domain error. The details stay in the log;
// the user only learns that something unexpected happened.
const CodeInternal = "internal_error"

// ErrorPayload is how a failed service call reaches the frontend: a stable code and parameters.
// The frontend translates it into a PT-BR message; no user-facing text is built here.
type ErrorPayload struct {
	Code   string         `json:"code"`
	Params map[string]any `json:"params,omitempty"`
}

// ToPayload maps an error to its payload. Domain errors keep their code and parameters;
// anything else becomes CodeInternal and is logged.
func ToPayload(err error) ErrorPayload {
	if e, ok := errs.As(err); ok {
		return ErrorPayload{Code: e.Code, Params: e.Params}
	}
	slog.Error("unexpected service error", "error", err)
	return ErrorPayload{Code: CodeInternal}
}

// MarshalError is the Wails error marshaler (application.Options.MarshalError): the JSON of the
// payload reaches the frontend as the `cause` of the rejected call.
func MarshalError(err error) []byte {
	b, mErr := json.Marshal(ToPayload(err))
	if mErr != nil {
		slog.Error("marshal error payload", "error", mErr)
		return nil // Wails falls back to its default handling
	}
	return b
}
