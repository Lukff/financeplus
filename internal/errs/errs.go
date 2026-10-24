// Package errs defines the typed domain errors shared by the core packages. An error carries a
// stable code and parameters; services hand them to the frontend as {code, params} and the
// frontend renders the PT-BR message. The Go core never returns user-facing text.
package errs

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Error is a domain error identified by its Code. Two errors are equal for errors.Is when their
// codes match, so a package declares sentinels (var ErrUnbalanced = errs.New(...)) and returns
// copies with parameters (ErrUnbalanced.With("sum", 150)).
type Error struct {
	Code   string
	Params map[string]any
	cause  error
}

// New returns a sentinel error with the given stable code.
func New(code string) *Error {
	return &Error{Code: code}
}

// With returns a copy carrying key/value parameters (keys are strings; a dangling key is ignored).
func (e *Error) With(kv ...any) *Error {
	c := *e
	c.Params = make(map[string]any, len(e.Params)+len(kv)/2)
	for k, v := range e.Params {
		c.Params[k] = v
	}
	for i := 0; i+1 < len(kv); i += 2 {
		if key, ok := kv[i].(string); ok {
			c.Params[key] = kv[i+1]
		}
	}
	return &c
}

// Wrap returns a copy that unwraps to cause, so the underlying error stays available to
// errors.Is and errors.As and to logs.
func (e *Error) Wrap(cause error) *Error {
	c := *e
	c.cause = cause
	return &c
}

// Error is for logs and tests only: it is never shown to the user.
func (e *Error) Error() string {
	var b strings.Builder
	b.WriteString(e.Code)
	keys := make([]string, 0, len(e.Params))
	for k := range e.Params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(&b, " %s=%v", k, e.Params[k])
	}
	if e.cause != nil {
		fmt.Fprintf(&b, ": %v", e.cause)
	}
	return b.String()
}

// MarshalJSON gives the stable {"code", "params"} shape, so even a marshaler that knows nothing
// about this package (Wails falls back to encoding/json) hands the frontend a usable payload.
func (e *Error) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Code   string         `json:"code"`
		Params map[string]any `json:"params,omitempty"`
	}{e.Code, e.Params})
}

// Is reports whether target is a domain error with the same code.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t.Code == e.Code
}

// Unwrap returns the wrapped cause, if any.
func (e *Error) Unwrap() error { return e.cause }

// As finds the first domain error in err's chain.
func As(err error) (*Error, bool) {
	var e *Error
	if errors.As(err, &e) {
		return e, true
	}
	return nil, false
}
