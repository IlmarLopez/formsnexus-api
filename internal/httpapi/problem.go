package httpapi

import (
	"bytes"
	_ "embed" // For the error page.
	"encoding/json"
	"errors"
	"html/template"
	"math"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/IlmarLopez/formsnexus-api/internal/form"
	"github.com/IlmarLopez/formsnexus-api/internal/submission"
)

// problemBase precedes the name of a problem in its type, which is also the
// address of the page that explains it.
const problemBase = "https://formsnexus.com/problems/"

//go:embed problem.html
var problemHTML string

var problemPage = template.Must(template.New("problem").Parse(problemHTML))

// problem is an error response, as defined in RFC 9457.
type problem struct {
	status int
	name   string // The last part of the type.
	detail string
	errors []submission.Problem
}

func (p *problem) Error() string {
	return "httpapi: " + p.name
}

var (
	errMalformedBody        = &problem{status: http.StatusBadRequest, name: "malformed-body", detail: "The body does not match its Content-Type, or it is not a JSON object."}
	errOriginNotAllowed     = &problem{status: http.StatusForbidden, name: "origin-not-allowed", detail: "This form does not accept messages from this site."}
	errNotFound             = &problem{status: http.StatusNotFound, name: "not-found", detail: "There is nothing at this address."}
	errFormNotFound         = &problem{status: http.StatusNotFound, name: "form-not-found", detail: "The form does not exist or is inactive."}
	errMethodNotAllowed     = &problem{status: http.StatusMethodNotAllowed, name: "method-not-allowed", detail: "This address only accepts messages sent with POST."}
	errBodyTooLarge         = &problem{status: http.StatusRequestEntityTooLarge, name: "body-too-large", detail: "The message must not exceed 32 KB."}
	errUnsupportedMediaType = &problem{status: http.StatusUnsupportedMediaType, name: "unsupported-media-type", detail: "The Content-Type must be application/json, application/x-www-form-urlencoded or multipart/form-data."}
	errQuotaExceeded        = &problem{status: http.StatusTooManyRequests, name: "quota-exceeded", detail: "The form reached its monthly limit of messages."}
	errInternal             = &problem{status: http.StatusInternalServerError, name: "internal-error", detail: "The message was not received. Try again later."}
)

// problemFor returns the response for err. Errors without a specific response
// become errInternal, which does not reveal the cause.
func problemFor(err error) *problem {
	var p *problem
	if errors.As(err, &p) {
		return p
	}
	var invalid *submission.InvalidError
	if errors.As(err, &invalid) {
		return &problem{
			status: http.StatusUnprocessableEntity,
			name:   "invalid-fields",
			detail: "One or more fields are invalid.",
			errors: invalid.Problems,
		}
	}
	if errors.Is(err, form.ErrNotFound) {
		return errFormNotFound
	}
	if errors.Is(err, form.ErrQuotaExceeded) {
		return errQuotaExceeded
	}
	return errInternal
}

// writeError writes and logs the response for err.
func (h *handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	p := problemFor(err)
	log := h.log.With("form_id", r.PathValue("form_id"), "problem", p.name)
	if p == errInternal {
		log.ErrorContext(r.Context(), "request failed", "error", err)
	} else {
		log.InfoContext(r.Context(), "request rejected")
	}

	contentType, render := "application/problem+json", p.json
	if acceptsHTML(r) {
		contentType, render = "text/html; charset=utf-8", p.html
	}
	body, err := render()
	if err != nil {
		log.ErrorContext(r.Context(), "rendering problem", "error", err)
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(p.status)
	if _, err := w.Write(body); err != nil {
		log.ErrorContext(r.Context(), "writing problem", "error", err)
	}
}

// json omits the optional members status and title, which would repeat the
// status code and the type.
func (p *problem) json() ([]byte, error) {
	type fieldError struct {
		Field  string `json:"field,omitempty"`
		Detail string `json:"detail"`
	}
	body := struct {
		Type   string       `json:"type"`
		Detail string       `json:"detail"`
		Errors []fieldError `json:"errors,omitempty"`
	}{Type: problemBase + p.name, Detail: p.detail}
	for _, e := range p.errors {
		body.Errors = append(body.Errors, fieldError(e))
	}
	return json.Marshal(body)
}

func (p *problem) html() ([]byte, error) {
	var page bytes.Buffer
	err := problemPage.Execute(&page, map[string]any{
		"Title":  http.StatusText(p.status),
		"Detail": p.detail,
		"Errors": p.errors,
	})
	return page.Bytes(), err
}

// setRetryAfter tells the client to wait for d, rounded up to seconds.
func setRetryAfter(w http.ResponseWriter, d time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(d.Seconds()))))
}

// acceptsHTML reports whether r names text/html in its Accept header, as
// browsers do when they send a form without JavaScript. A wildcard does not
// count, because fetch sends it by default.
func acceptsHTML(r *http.Request) bool {
	for accepted := range strings.SplitSeq(strings.Join(r.Header.Values("Accept"), ","), ",") {
		mediaType, params, err := mime.ParseMediaType(accepted)
		if err != nil || mediaType != "text/html" {
			continue
		}
		q, err := strconv.ParseFloat(params["q"], 64)
		return err != nil || q > 0 // Without a valid q, the default is 1.
	}
	return false
}
