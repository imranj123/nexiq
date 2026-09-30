// Package httpx holds the HTTP plumbing shared by every cloud listener:
// request ids, client addresses, security headers, panic recovery, access
// logs, metrics and RFC 9457 problem responses.
package httpx

import (
	"encoding/json"
	"net/http"
)

// ProblemContentType is the media type of error responses (RFC 9457).
const ProblemContentType = "application/problem+json"

// Problem is an RFC 9457 problem detail. Code (a stable, machine-readable
// reason such as "device_offline") and RequestID are extension members.
type Problem struct {
	Type      string         `json:"type,omitempty" doc:"A URI reference that identifies the problem type; about:blank when the status says it all." example:"about:blank"`
	Title     string         `json:"title" doc:"A short summary of the problem type." example:"Conflict"`
	Status    int            `json:"status" doc:"The HTTP status code." example:"409"`
	Detail    string         `json:"detail,omitempty" doc:"What went wrong, for a person to read." example:"The screen is not connected; check it is online and try again."`
	Instance  string         `json:"instance,omitempty" doc:"The request path that failed."`
	Code      string         `json:"code,omitempty" doc:"A stable reason clients can branch on." example:"device_offline"`
	RequestID string         `json:"request_id,omitempty" doc:"Quote this when reporting the problem." example:"req_5f0c1e2a9b7d4c3e8f6a1b2c"`
	Errors    []*ErrorDetail `json:"errors,omitempty" doc:"Individual validation failures."`

	// Header is sent with the response (Retry-After, say); never serialised.
	Header http.Header `json:"-"`
}

// ErrorDetail is one validation failure.
type ErrorDetail struct {
	Message  string `json:"message,omitempty" doc:"What is wrong with the value."`
	Location string `json:"location,omitempty" doc:"Where the value is, such as body.items[0].duration_sec."`
	Value    any    `json:"value,omitempty" doc:"The offending value."`
}

// WriteProblem writes a problem response for r with the given status, code
// and detail. Handlers outside the typed API (the device gateway, panics,
// unknown routes) use it so every error has one shape.
func WriteProblem(w http.ResponseWriter, r *http.Request, status int, code, detail string) {
	p := &Problem{
		Type:      "about:blank",
		Title:     http.StatusText(status),
		Status:    status,
		Detail:    detail,
		Code:      code,
		RequestID: RequestID(r.Context()),
	}
	if r.URL != nil {
		p.Instance = r.URL.Path
	}
	w.Header().Set("Content-Type", ProblemContentType)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(p)
}

// Error implements error, so a *Problem can be returned by API handlers.
func (p *Problem) Error() string { return p.Detail }

// GetStatus implements huma.StatusError.
func (p *Problem) GetStatus() int { return p.Status }

// ContentType implements huma.ContentTypeFilter: problems are always
// application/problem+json, whatever the client asked for.
func (p *Problem) ContentType(string) string { return ProblemContentType }

// GetHeaders implements huma.HeadersError, so a problem can carry headers
// such as Retry-After.
func (p *Problem) GetHeaders() http.Header { return p.Header }
