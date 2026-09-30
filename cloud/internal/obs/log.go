// Package obs sets up logging, metrics and tracing for the cloud processes.
package obs

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"sync"

	"go.opentelemetry.io/otel/trace"
)

// NewLogger returns the process logger, writing JSON or text to w. Records
// logged with a context also carry the attributes attached to it by With and
// Annotate, and the trace and span ids when the request is traced.
func NewLogger(w io.Writer, format string, level slog.Leveler) *slog.Logger {
	opts := &slog.HandlerOptions{Level: level}
	var h slog.Handler
	if format == "text" {
		h = slog.NewTextHandler(w, opts)
	} else {
		h = slog.NewJSONHandler(w, opts)
	}
	return slog.New(contextHandler{h})
}

type scopeKey struct{}

// scope is the mutable set of attributes of one request or connection. Inner
// layers learn things (the organization, the device) that outer layers log.
type scope struct {
	mu    sync.Mutex
	attrs []slog.Attr
}

func (s *scope) snapshot() []slog.Attr {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.attrs)
}

// With returns a context whose log records carry attrs in addition to the
// attributes ctx already carries. Annotate on the result does not change ctx.
func With(ctx context.Context, attrs ...slog.Attr) context.Context {
	var inherited []slog.Attr
	if s, ok := ctx.Value(scopeKey{}).(*scope); ok {
		inherited = s.snapshot()
	}
	return context.WithValue(ctx, scopeKey{}, &scope{attrs: append(inherited, attrs...)})
}

// Annotate adds attrs to the scope ctx carries, so that every later record
// logged with any context of the same scope includes them (the access log,
// for example, learns the organization the auth layer resolved). It does
// nothing when ctx has no scope.
func Annotate(ctx context.Context, attrs ...slog.Attr) {
	s, ok := ctx.Value(scopeKey{}).(*scope)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range attrs {
		if i := slices.IndexFunc(s.attrs, func(b slog.Attr) bool { return b.Key == a.Key }); i >= 0 {
			s.attrs[i] = a
			continue
		}
		s.attrs = append(s.attrs, a)
	}
}

type contextHandler struct{ slog.Handler }

func (h contextHandler) Handle(ctx context.Context, r slog.Record) error {
	if s, ok := ctx.Value(scopeKey{}).(*scope); ok {
		r.AddAttrs(s.snapshot()...)
	}
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		r.AddAttrs(slog.String("trace_id", sc.TraceID().String()), slog.String("span_id", sc.SpanID().String()))
	}
	return h.Handler.Handle(ctx, r)
}

func (h contextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return contextHandler{h.Handler.WithAttrs(attrs)}
}

func (h contextHandler) WithGroup(name string) slog.Handler {
	return contextHandler{h.Handler.WithGroup(name)}
}
