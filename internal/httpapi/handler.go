// Package httpapi serves the FormsNexus API over HTTP. The contract is in
// openapi.yaml.
package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/IlmarLopez/formsnexus-api/internal/form"
	"github.com/IlmarLopez/formsnexus-api/internal/submission"
)

const (
	submissionsPath    = "/v1/forms/{form_id}/submissions"
	submissionsMethods = "OPTIONS, POST"
)

// Store keeps the forms and their submissions.
type Store interface {
	// Form returns the form with the given ID, or form.ErrNotFound.
	Form(ctx context.Context, id string) (*form.Form, error)

	// SaveSubmission stores s and counts it in the month in which it was
	// received. It returns form.ErrQuotaExceeded, and stores nothing, if that
	// month already has limit submissions.
	SaveSubmission(ctx context.Context, s *submission.Submission, limit int) error
}

type handler struct {
	store Store
	log   *slog.Logger
	now   func() time.Time
}

// New returns the handler of the API. It never logs what visitors write.
func New(store Store, log *slog.Logger) http.Handler {
	h := &handler{store: store, log: log, now: time.Now}
	return h.routes()
}

func (h *handler) routes() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("POST "+submissionsPath, h.handle(h.createSubmission))
	mux.Handle("OPTIONS "+submissionsPath, h.handle(h.preflight))
	// The patterns without a method catch what the others do not, so that those
	// errors have our format too.
	mux.Handle(submissionsPath, h.handle(methodNotAllowed))
	mux.Handle("/", h.handle(notFound))
	return mux
}

// handle adapts f, whose error becomes the response.
func (h *handler) handle(f func(http.ResponseWriter, *http.Request) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The response depends on these headers, also when it is an error.
		w.Header().Set("Vary", "Accept, Origin")
		if err := f(w, r); err != nil {
			h.writeError(w, r, err)
		}
	})
}

func (h *handler) createSubmission(w http.ResponseWriter, r *http.Request) error {
	f, err := h.openForm(w, r)
	if err != nil {
		return err
	}
	fields, err := decodeFields(w, r)
	if err != nil {
		return err
	}

	now := h.now()
	s, err := submission.New(f.ID, fields, now)
	if errors.Is(err, submission.ErrBot) {
		return h.pretendSuccess(w, r, f, now)
	}
	if err != nil {
		return err
	}

	err = h.store.SaveSubmission(r.Context(), s, f.Limit())
	if errors.Is(err, form.ErrQuotaExceeded) {
		setRetryAfter(w, form.UntilNextMonth(now))
	}
	if err != nil {
		return err
	}
	h.log.InfoContext(r.Context(), "submission accepted", "form_id", f.ID, "submission_id", s.ID)
	writeCreated(w, r, f, s.ID)
	return nil
}

// pretendSuccess answers a bot as if its submission had been stored, so that it
// does not learn to avoid the trap. The log allows noticing if the trap catches
// real visitors.
func (h *handler) pretendSuccess(w http.ResponseWriter, r *http.Request, f *form.Form, now time.Time) error {
	id, err := submission.NewID(now)
	if err != nil {
		return err
	}
	h.log.InfoContext(r.Context(), "submission discarded", "form_id", f.ID, "reason", "botcheck")
	writeCreated(w, r, f, id)
	return nil
}

func (h *handler) preflight(w http.ResponseWriter, r *http.Request) error {
	if _, err := h.openForm(w, r); err != nil {
		return err
	}
	allowPreflight(w)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// openForm returns the form in the URL if it is active and accepts the origin
// of the request.
func (h *handler) openForm(w http.ResponseWriter, r *http.Request) (*form.Form, error) {
	f, err := h.store.Form(r.Context(), r.PathValue("form_id"))
	if err != nil {
		return nil, err
	}
	if !f.Active {
		return nil, form.ErrNotFound
	}
	origin := r.Header.Get("Origin")
	if !f.AllowsOrigin(origin) {
		return nil, errOriginNotAllowed
	}
	allowOrigin(w, origin)
	return f, nil
}

// writeCreated sends browsers back to the site of the form, and tells any other
// client where the submission is.
func writeCreated(w http.ResponseWriter, r *http.Request, f *form.Form, id string) {
	if acceptsHTML(r) {
		w.Header().Set("Location", f.ReturnURL)
		w.WriteHeader(http.StatusSeeOther)
		return
	}
	w.Header().Set("Location", "/v1/forms/"+f.ID+"/submissions/"+id)
	w.WriteHeader(http.StatusCreated)
}

func methodNotAllowed(w http.ResponseWriter, _ *http.Request) error {
	w.Header().Set("Allow", submissionsMethods)
	return errMethodNotAllowed
}

func notFound(http.ResponseWriter, *http.Request) error {
	return errNotFound
}
