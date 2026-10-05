package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/nexiq/signage/cloud/internal/httpx"
)

// Problem codes: stable, machine-readable reasons clients may branch on. The
// detail text is for people and may change.
const (
	CodeBadRequest         = "bad_request"
	CodeUnauthorized       = "unauthorized"
	CodeInvalidCredentials = "invalid_credentials" //nolint:gosec // G101: a problem code, not a credential
	CodeForbidden          = "forbidden"
	CodeNotFound           = "not_found"
	CodeMethodNotAllowed   = "method_not_allowed"
	CodeConflict           = "conflict"
	CodePayloadTooLarge    = "payload_too_large"
	CodeUnsupportedType    = "unsupported_media_type"
	CodeValidation         = "validation_failed"
	CodeRateLimited        = "rate_limited"
	CodeInternal           = "internal"
	CodeUnavailable        = "unavailable"

	CodeOrgRequired      = "organization_required"
	CodeOrgNotFound      = "organization_not_found"
	CodeOrgSuspended     = "organization_suspended"
	CodeInvalidReference = "invalid_reference"
	CodeInvalidCursor    = "invalid_cursor"
	CodeDeviceOffline    = "device_offline"
	CodePairingCode      = "pairing_code_invalid"
	CodeTemplateReadOnly = "template_read_only"
	CodeAlreadyDecided   = "already_decided"
	CodeSelfApproval     = "self_approval"

	CodeUnknownHost      = "unknown_host"
	CodeCSRF             = "csrf_check_failed"
	CodeWrongHost        = "session_not_valid_here"
	CodeOrgMismatch      = "organization_mismatch"
	CodeOrgDeleted       = "organization_deleted"
	CodeOrgMoved         = "organization_moved"
	CodePlatformOnly     = "platform_console_only"
	CodeMFARequired      = "mfa_required"
	CodeInvalidCode      = "invalid_code"
	CodeChallengeInvalid = "challenge_invalid"
	CodeWeakPassword     = "weak_password"
	CodeTokenInvalid     = "token_invalid"
	CodeEmailTaken       = "email_taken"
	CodeSlugTaken        = "slug_taken"
	CodeSlugInvalid      = "slug_invalid"
	CodeAlreadyMember    = "already_member"
	CodeLastOwner        = "last_owner"
	CodeStaffAccount     = "staff_account"
	CodeWorkspaceInUse   = "workspace_in_use"
	CodeMFAEnabled       = "mfa_already_enabled"
	CodeInsufficientRole = "insufficient_role"

	CodeInUse               = "in_use"
	CodeVersionConflict     = "version_conflict"
	CodeAlreadyPending      = "already_pending"
	CodeChangedSinceRequest = "changed_since_request"
	CodeFeatureDisabled     = "feature_disabled"
	CodeIdempotencyReused   = "idempotency_key_reused"
	CodeIdempotencyBusy     = "idempotency_key_in_use"
	CodeQuotaExceeded       = "quota_exceeded"
	CodeUploadIncomplete    = "upload_incomplete"

	CodePlanLimit          = "plan_limit"
	CodeCardRequired       = "card_required"
	CodePaymentRequired    = "payment_required"
	CodeUnknownPlan        = "unknown_plan"
	CodePlanExists         = "plan_exists"
	CodeBillingUnavailable = "billing_unavailable"
	CodeAlreadySubscribed  = "already_subscribed"
	CodeNotSubscribed      = "not_subscribed"
	CodeCaptchaFailed      = "captcha_failed"
	CodeTermsRequired      = "terms_required"
	CodeSignupClosed       = "signup_closed"
)

var codeByStatus = map[int]string{
	http.StatusBadRequest:            CodeBadRequest,
	http.StatusPaymentRequired:       CodePaymentRequired,
	http.StatusUnauthorized:          CodeUnauthorized,
	http.StatusForbidden:             CodeForbidden,
	http.StatusNotFound:              CodeNotFound,
	http.StatusMethodNotAllowed:      CodeMethodNotAllowed,
	http.StatusConflict:              CodeConflict,
	http.StatusPreconditionFailed:    CodeVersionConflict,
	http.StatusRequestEntityTooLarge: CodePayloadTooLarge,
	http.StatusUnsupportedMediaType:  CodeUnsupportedType,
	http.StatusUnprocessableEntity:   CodeValidation,
	http.StatusTooManyRequests:       CodeRateLimited,
	http.StatusInternalServerError:   CodeInternal,
	http.StatusServiceUnavailable:    CodeUnavailable,
}

// internalDetail is all a client learns about a server-side failure; the
// cause is logged with the request id the client can quote.
const internalDetail = "Something went wrong on our side. Try again; if it keeps happening, contact support with the request id."

// problem builds an error response. Handlers return it as an error.
func problem(status int, code, detail string) *httpx.Problem {
	return &httpx.Problem{
		Type:   "about:blank",
		Title:  http.StatusText(status),
		Status: status,
		Code:   code,
		Detail: detail,
	}
}

// retryAfter adds a Retry-After header to p.
func retryAfter(p *httpx.Problem, d time.Duration) *httpx.Problem {
	secs := max(1, int(d.Round(time.Second)/time.Second))
	p.Header = http.Header{"Retry-After": []string{strconv.Itoa(secs)}}
	return p
}

func notFound(what string) error {
	return problem(http.StatusNotFound, CodeNotFound, what+" was not found.")
}

func init() {
	// Every error the API writes — ours, Huma's validation errors, panics
	// turned into 500s — is an RFC 9457 problem.
	huma.NewError = func(status int, msg string, errs ...error) huma.StatusError {
		p := problem(status, codeByStatus[status], msg)
		if status < 500 {
			for _, err := range errs {
				if err == nil {
					continue
				}
				var d huma.ErrorDetailer
				if errors.As(err, &d) {
					ed := d.ErrorDetail()
					p.Errors = append(p.Errors, &httpx.ErrorDetail{Message: ed.Message, Location: ed.Location, Value: ed.Value})
				} else {
					p.Errors = append(p.Errors, &httpx.ErrorDetail{Message: err.Error()})
				}
			}
		}
		return p
	}
	huma.NewErrorWithContext = func(ctx huma.Context, status int, msg string, errs ...error) huma.StatusError {
		if status >= 500 {
			// Never tell a client why: log it, with the request's attributes.
			slog.ErrorContext(ctx.Context(), "request failed", "status", status, "detail", msg, "err", errors.Join(errs...))
			return problem(status, codeByStatus[status], internalDetail)
		}
		return huma.NewError(status, msg, errs...)
	}
	// Arrays in this API are never null (handlers always send a slice).
	huma.DefaultArrayNullable = false
}

// completeProblem fills the request-scoped members of every problem the API
// writes, however it was created.
func completeProblem(ctx huma.Context, _ string, v any) (any, error) {
	if p, ok := v.(*httpx.Problem); ok {
		if p.RequestID == "" {
			p.RequestID = httpx.RequestID(ctx.Context())
		}
		if p.Instance == "" {
			p.Instance = ctx.URL().Path
		}
		if p.Type == "" {
			p.Type = "about:blank"
		}
		if p.Code == "" {
			p.Code = codeByStatus[p.Status]
		}
	}
	return v, nil
}
