package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/nexiq/signage/cloud/internal/authn"
	"github.com/nexiq/signage/cloud/internal/httpx"
	"github.com/nexiq/signage/cloud/internal/store"
)

// IdempotencyHeader lets a client retry a POST safely: the same key, from
// the same session, gets the first response again instead of a second
// playlist, claim or invitation.
const IdempotencyHeader = "Idempotency-Key"

// replayCap is the largest response kept for a replay; a larger one is not
// kept, and a retry runs again.
const replayCap = 1 << 20

// idempotent wraps the API: a POST carrying an Idempotency-Key runs once
// per key and session; a retry with the same key and request is answered
// from the stored response (Idempotent-Replayed: true), one with another
// request is 422 idempotency_key_reused, and one while the first still
// runs is 409 idempotency_key_in_use. Responses of 500 and above are not
// kept, so a retry after our failure runs again. Anonymous requests (the
// sign-in flows, which are safe to retry) pass straight through.
func idempotent(s *store.Store, log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get(IdempotencyHeader)
		if r.Method != http.MethodPost || key == "" {
			next.ServeHTTP(w, r)
			return
		}
		if len(key) > 255 || strings.IndexFunc(key, func(c rune) bool { return c < 0x21 || c > 0x7e }) >= 0 {
			httpx.WriteProblem(w, r, http.StatusBadRequest, CodeBadRequest,
				"The Idempotency-Key must be 1 to 255 visible ASCII characters, such as a UUID.")
			return
		}
		req := authn.FromHTTP(r)
		credential := req.Cookie
		if credential == "" {
			credential = strings.TrimPrefix(req.Authorization, "Bearer ")
		}
		if credential == "" {
			next.ServeHTTP(w, r)
			return
		}
		principal := sha256.Sum256([]byte("nexiq-idempotency\x00" + credential))
		who := hex.EncodeToString(principal[:])

		body, err := io.ReadAll(io.LimitReader(r.Body, 32<<20))
		if err != nil {
			httpx.WriteProblem(w, r, http.StatusBadRequest, CodeBadRequest, "The request body could not be read.")
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		h := sha256.New()
		h.Write([]byte(r.Method + " " + r.URL.RequestURI() + " " + r.Header.Get(authn.OrgSlugHeader) + "\x00"))
		h.Write(body)
		hash := h.Sum(nil)

		ctx := r.Context()
		prior, err := s.ClaimIdempotencyKey(ctx, who, key, r.Method, r.URL.Path, hash)
		if err != nil {
			log.ErrorContext(ctx, "idempotency key", "err", err)
			httpx.WriteProblem(w, r, http.StatusServiceUnavailable, CodeUnavailable, "Try again in a moment.")
			return
		}
		if prior != nil {
			switch {
			case !bytes.Equal(prior.RequestHash, hash):
				httpx.WriteProblem(w, r, http.StatusUnprocessableEntity, CodeIdempotencyReused,
					"This Idempotency-Key was used for a different request; send a new key for a new request.")
			case prior.Status == 0:
				w.Header().Set("Retry-After", "1")
				httpx.WriteProblem(w, r, http.StatusConflict, CodeIdempotencyBusy,
					"The first request with this Idempotency-Key is still running; retry in a moment.")
			default:
				if prior.ContentType != "" {
					w.Header().Set("Content-Type", prior.ContentType)
				}
				if prior.ETag != "" {
					w.Header().Set("ETag", prior.ETag)
				}
				w.Header().Set("Idempotent-Replayed", "true")
				w.WriteHeader(prior.Status)
				_, _ = w.Write(prior.Body) //nolint:gosec // G705: our own earlier response, replayed with its own content type
			}
			return
		}

		rec := &recorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		// The response is out; keeping it must outlive a cancelled request.
		bg := context.WithoutCancel(ctx)
		if rec.status >= 500 || rec.overflow {
			if err := s.ReleaseIdempotencyKey(bg, who, key); err != nil {
				log.ErrorContext(ctx, "release idempotency key", "err", err)
			}
			return
		}
		if err := s.CompleteIdempotencyKey(bg, who, key, store.IdempotentResponse{
			Status: rec.status, ContentType: w.Header().Get("Content-Type"), ETag: w.Header().Get("ETag"), Body: rec.body.Bytes(),
		}); err != nil {
			log.ErrorContext(ctx, "store idempotent response", "err", err)
		}
	})
}

// recorder passes a response through and keeps a copy of it.
type recorder struct {
	http.ResponseWriter
	status   int
	body     bytes.Buffer
	overflow bool
	wrote    bool
}

func (r *recorder) WriteHeader(code int) {
	if !r.wrote {
		r.status, r.wrote = code, true
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *recorder) Write(b []byte) (int, error) {
	r.wrote = true
	if !r.overflow {
		if r.body.Len()+len(b) > replayCap {
			r.overflow = true
			r.body.Reset()
		} else {
			r.body.Write(b)
		}
	}
	return r.ResponseWriter.Write(b)
}

func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
