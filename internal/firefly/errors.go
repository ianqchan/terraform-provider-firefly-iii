package firefly

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// APIError is the typed error returned for any non-2xx HTTP response.
//
// Firefly returns two body shapes:
//
//	{"message": "Unauthenticated."}
//	{"message": "The given data was invalid.", "errors": {"name": ["..."]}}
//
// Both are decoded into this struct. Use errors.As to extract it.
type APIError struct {
	Status  int
	Message string
	Errors  map[string][]string
	TraceID string
	Body    string // raw body, populated if JSON decoding fails
}

func (e *APIError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "firefly: %d", e.Status)
	if e.Message != "" {
		fmt.Fprintf(&b, " %s", e.Message)
	}
	if len(e.Errors) > 0 {
		b.WriteString(" (")
		first := true
		for field, msgs := range e.Errors {
			if !first {
				b.WriteString("; ")
			}
			first = false
			fmt.Fprintf(&b, "%s: %s", field, strings.Join(msgs, ", "))
		}
		b.WriteString(")")
	}
	if e.TraceID != "" {
		fmt.Fprintf(&b, " [trace_id=%s]", e.TraceID)
	}
	if e.Message == "" && len(e.Errors) == 0 && e.Body != "" {
		fmt.Fprintf(&b, " body=%q", truncate(e.Body, 500))
	}
	return b.String()
}

// IsNotFound reports whether err is an APIError with status 404.
// Provider resource Read methods use this to detect that the upstream
// object has been deleted out-of-band.
func IsNotFound(err error) bool {
	ae, ok := err.(*APIError)
	if !ok {
		// Try errors.As path; cheap fallback.
		type causer interface{ Unwrap() error }
		for c, ok := err.(causer); ok && c != nil; c, ok = c.Unwrap().(causer) {
			if ae, ok = c.Unwrap().(*APIError); ok {
				break
			}
		}
	}
	return ae != nil && ae.Status == http.StatusNotFound
}

// checkStatus consumes the response on error and returns a typed
// APIError; on 2xx it leaves the body intact for the caller to decode.
func checkStatus(resp *http.Response) error {
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	body, _ := io.ReadAll(resp.Body)
	ae := &APIError{
		Status:  resp.StatusCode,
		TraceID: resp.Header.Get("X-Trace-Id"),
		Body:    string(body),
	}
	// Attempt to decode the structured error body. Errors here are
	// ignored - the raw body is already in ae.Body for display.
	var parsed struct {
		Message string              `json:"message"`
		Errors  map[string][]string `json:"errors"`
	}
	if err := json.Unmarshal(body, &parsed); err == nil {
		ae.Message = parsed.Message
		ae.Errors = parsed.Errors
	}
	return ae
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
