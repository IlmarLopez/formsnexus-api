package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/IlmarLopez/formsnexus-api/internal/form"
	"github.com/IlmarLopez/formsnexus-api/internal/submission"
)

const (
	formID    = "01JG8Z"
	path      = "/v1/forms/" + formID + "/submissions"
	origin    = "https://example.com"
	returnURL = "https://example.com/gracias"

	jsonType      = "application/json"
	formType      = "application/x-www-form-urlencoded"
	multipartType = "multipart/form-data; boundary=X"

	// What Chrome sends when a form is submitted without JavaScript.
	browserAccept = "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"
)

// Half an hour before the quota restarts.
var now = time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC)

// newStore returns a store with one active form that accepts every submission.
func newStore() *StoreMock {
	return &StoreMock{
		FormFunc: func(_ context.Context, id string) (*form.Form, error) {
			if id != formID {
				return nil, form.ErrNotFound
			}
			return &form.Form{
				ID:       formID,
				Active:   true,
				Settings: form.Settings{ReturnURL: returnURL, Origins: []string{origin}, MonthlyLimit: 10},
			}, nil
		},
		SaveSubmissionFunc: func(context.Context, *submission.Submission, int) error { return nil },
	}
}

// newTestHandler returns a handler with a fixed clock, and its log.
func newTestHandler(store Store) (http.Handler, *bytes.Buffer) {
	var log bytes.Buffer
	h := &handler{
		store: store,
		log:   slog.New(slog.NewTextHandler(&log, nil)),
		now:   func() time.Time { return now },
	}
	return h.routes(), &log
}

func post(contentType, body string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	r.Header.Set("Content-Type", contentType)
	r.Header.Set("Origin", origin)
	r.Header.Set("Accept", "*/*")
	return r
}

func serve(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func wantHeader(t *testing.T, w *httptest.ResponseRecorder, name, want string) {
	t.Helper()
	if got := w.Header().Get(name); got != want {
		t.Errorf("%s = %q, want %q", name, got, want)
	}
}

func TestCreateSubmission(t *testing.T) {
	store := newStore()
	h, _ := newTestHandler(store)
	w := serve(h, post(jsonType, `{"name": "Ana", "email": "ana@example.com", "text": "Hola"}`))

	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body: %s", w.Code, w.Body)
	}
	if w.Body.Len() != 0 {
		t.Errorf("body = %q, want it empty", w.Body)
	}
	calls := store.SaveSubmissionCalls()
	if len(calls) != 1 {
		t.Fatalf("SaveSubmission was called %d times, want 1", len(calls))
	}
	s := calls[0].S
	want := submission.Fields{
		{Name: "name", Values: []string{"Ana"}},
		{Name: "email", Values: []string{"ana@example.com"}},
		{Name: "text", Values: []string{"Hola"}},
	}
	if !reflect.DeepEqual(s.Fields, want) {
		t.Errorf("Fields = %q, want %q", s.Fields, want)
	}
	if s.FormID != formID || !s.ReceivedAt.Equal(now) {
		t.Errorf("saved for form %q at %v, want %q at %v", s.FormID, s.ReceivedAt, formID, now)
	}
	if calls[0].Limit != 10 {
		t.Errorf("limit = %d, want the one of the form, 10", calls[0].Limit)
	}
	wantHeader(t, w, "Location", path+"/"+s.ID)
	wantHeader(t, w, "Vary", "Accept, Origin")
	wantHeader(t, w, "Access-Control-Allow-Origin", origin)
	wantHeader(t, w, "Access-Control-Expose-Headers", "Location, Retry-After")
}

func TestCreateSubmissionFromBrowser(t *testing.T) {
	store := newStore()
	h, _ := newTestHandler(store)
	r := post(formType, "text=Hola")
	r.Header.Set("Accept", browserAccept)
	w := serve(h, r)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want 303", w.Code)
	}
	wantHeader(t, w, "Location", returnURL)
	if n := len(store.SaveSubmissionCalls()); n != 1 {
		t.Errorf("SaveSubmission was called %d times, want 1", n)
	}
}

// A bot must not be able to tell that its submission was discarded.
func TestBotSeesSuccess(t *testing.T) {
	for _, tt := range []struct {
		accept   string
		status   int
		location *regexp.Regexp
	}{
		{"*/*", http.StatusCreated, regexp.MustCompile("^" + path + "/[0-9A-Z]{26}$")},
		{browserAccept, http.StatusSeeOther, regexp.MustCompile("^" + returnURL + "$")},
	} {
		store := newStore()
		h, log := newTestHandler(store)
		r := post(formType, "text=Hola&botcheck=on")
		r.Header.Set("Accept", tt.accept)
		w := serve(h, r)

		if w.Code != tt.status {
			t.Errorf("status = %d, want %d", w.Code, tt.status)
		}
		if got := w.Header().Get("Location"); !tt.location.MatchString(got) {
			t.Errorf("Location = %q, want it to match %v", got, tt.location)
		}
		if n := len(store.SaveSubmissionCalls()); n != 0 {
			t.Errorf("SaveSubmission was called %d times, want 0", n)
		}
		if !strings.Contains(log.String(), "reason=botcheck") {
			t.Errorf("the log does not count the discarded submission: %s", log)
		}
	}
}

func TestErrors(t *testing.T) {
	with := func(r *http.Request, header, value string) *http.Request {
		r.Header.Set(header, value)
		return r
	}
	request := func(method, target string) *http.Request {
		return httptest.NewRequest(method, target, nil)
	}
	valid := func() *http.Request { return post(jsonType, `{"text": "Hola"}`) }

	tests := []struct {
		name    string
		request func() *http.Request
		change  func(*StoreMock)
		status  int
		problem string
		headers map[string]string
		noCORS  bool // The site cannot read the response.
	}{
		{name: "malformed JSON", request: func() *http.Request { return post(jsonType, `{"text": `) },
			status: 400, problem: "malformed-body"},
		{name: "malformed form", request: func() *http.Request { return post(formType, "text=%zz") },
			status: 400, problem: "malformed-body"},
		{name: "malformed multipart", request: func() *http.Request { return post(multipartType, "Hola") },
			status: 400, problem: "malformed-body"},
		{name: "other origin", request: func() *http.Request { return with(valid(), "Origin", "https://evil.example") },
			status: 403, problem: "origin-not-allowed", noCORS: true},
		{name: "null origin", request: func() *http.Request { return with(valid(), "Origin", "null") },
			status: 403, problem: "origin-not-allowed", noCORS: true},
		{name: "unknown form", request: func() *http.Request { return request("POST", "/v1/forms/other/submissions") },
			status: 404, problem: "form-not-found", noCORS: true},
		{name: "inactive form", request: valid,
			change: func(s *StoreMock) {
				s.FormFunc = func(context.Context, string) (*form.Form, error) { return &form.Form{ID: formID}, nil }
			},
			status: 404, problem: "form-not-found", noCORS: true},
		{name: "unknown path", request: func() *http.Request { return request("GET", "/v1/other") },
			status: 404, problem: "not-found", noCORS: true},
		{name: "trailing slash", request: func() *http.Request { return request("POST", path+"/") },
			status: 404, problem: "not-found", noCORS: true},
		{name: "GET", request: func() *http.Request { return request("GET", path) },
			status: 405, problem: "method-not-allowed", headers: map[string]string{"Allow": "OPTIONS, POST"}, noCORS: true},
		{name: "DELETE", request: func() *http.Request { return request("DELETE", path) },
			status: 405, problem: "method-not-allowed", headers: map[string]string{"Allow": "OPTIONS, POST"}, noCORS: true},
		{name: "large body", request: func() *http.Request { return post(formType, "text="+strings.Repeat("a", maxBodyBytes)) },
			status: 413, problem: "body-too-large"},
		{name: "unsupported type", request: func() *http.Request { return post("text/plain", "Hola") },
			status: 415, problem: "unsupported-media-type"},
		{name: "no type", request: func() *http.Request { return post("", "Hola") },
			status: 415, problem: "unsupported-media-type"},
		{name: "invalid email", request: func() *http.Request { return post(jsonType, `{"email": "ana"}`) },
			status: 422, problem: "invalid-fields"},
		{name: "quota", request: valid,
			change: func(s *StoreMock) {
				s.SaveSubmissionFunc = func(context.Context, *submission.Submission, int) error { return form.ErrQuotaExceeded }
			},
			status: 429, problem: "quota-exceeded", headers: map[string]string{"Retry-After": "1800"}},
		{name: "form lookup fails", request: valid,
			change: func(s *StoreMock) {
				s.FormFunc = func(context.Context, string) (*form.Form, error) { return nil, errors.New("table is down") }
			},
			status: 500, problem: "internal-error", noCORS: true},
		{name: "saving fails", request: valid,
			change: func(s *StoreMock) {
				s.SaveSubmissionFunc = func(context.Context, *submission.Submission, int) error { return errors.New("table is down") }
			},
			status: 500, problem: "internal-error"},
	}
	for _, tt := range tests {
		for _, format := range []struct{ name, accept, contentType string }{
			{"JSON", "*/*", "application/problem+json"},
			{"HTML", browserAccept, "text/html; charset=utf-8"},
		} {
			t.Run(tt.name+"/"+format.name, func(t *testing.T) {
				store := newStore()
				if tt.change != nil {
					tt.change(store)
				}
				h, log := newTestHandler(store)
				w := serve(h, with(tt.request(), "Accept", format.accept))

				if w.Code != tt.status {
					t.Errorf("status = %d, want %d", w.Code, tt.status)
				}
				wantHeader(t, w, "Content-Type", format.contentType)
				wantHeader(t, w, "Vary", "Accept, Origin")
				for name, want := range tt.headers {
					wantHeader(t, w, name, want)
				}
				cors := origin
				if tt.noCORS {
					cors = ""
				}
				wantHeader(t, w, "Access-Control-Allow-Origin", cors)
				if strings.Contains(w.Body.String(), "table is down") {
					t.Errorf("the response reveals the cause: %s", w.Body)
				}
				if tt.status == 500 && !strings.Contains(log.String(), "table is down") {
					t.Errorf("the log does not have the cause: %s", log)
				}
				if format.name == "JSON" {
					wantProblem(t, w.Body.Bytes(), tt.problem)
				}
			})
		}
	}
}

// wantProblem checks the members that every problem has, and that it does not
// have those that would repeat the status code.
func wantProblem(t *testing.T, body []byte, name string) {
	t.Helper()
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("body %q: %v", body, err)
	}
	if want := "https://formsnexus.com/problems/" + name; got["type"] != want {
		t.Errorf("type = %v, want %q", got["type"], want)
	}
	if got["detail"] == "" || got["detail"] == nil {
		t.Error("detail is empty")
	}
	for key := range got {
		if key != "type" && key != "detail" && key != "errors" {
			t.Errorf("unexpected member %q", key)
		}
	}
}

func TestInvalidFieldsBody(t *testing.T) {
	h, _ := newTestHandler(newStore())
	w := serve(h, post(jsonType, `{"email": "ana"}`))
	want := `{"type":"https://formsnexus.com/problems/invalid-fields",` +
		`"detail":"One or more fields are invalid.",` +
		`"errors":[{"field":"email","detail":"Must be a valid email address."}]}`
	if got := w.Body.String(); got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestErrorPageEscapes(t *testing.T) {
	h, _ := newTestHandler(newStore())
	r := post(jsonType, `{"<script>alert(1)</script>": {}}`)
	r.Header.Set("Accept", browserAccept)
	w := serve(h, r)
	if body := w.Body.String(); strings.Contains(body, "<script>") || !strings.Contains(body, "&lt;script&gt;") {
		t.Errorf("the page does not escape the name of the field: %s", body)
	}
}

func TestLogHidesContent(t *testing.T) {
	for _, body := range []string{
		`{"email": "secret@example.com", "secret": "secret"}`,
		`{"email": "secret", "secret": "secret"}`,
		`{"secret": {}}`,
		`{"secret": "secret", "botcheck": "secret"}`,
		`{"secret": `,
	} {
		h, log := newTestHandler(newStore())
		serve(h, post(jsonType, body))
		if log.Len() == 0 {
			t.Errorf("nothing was logged for %s", body)
		}
		if strings.Contains(log.String(), "secret") {
			t.Errorf("the log shows what the visitor wrote: %s", log)
		}
	}
}

func TestPreflight(t *testing.T) {
	h, _ := newTestHandler(newStore())
	r := httptest.NewRequest(http.MethodOptions, path, nil)
	r.Header.Set("Origin", origin)
	r.Header.Set("Access-Control-Request-Method", "POST")
	r.Header.Set("Access-Control-Request-Headers", "content-type")
	w := serve(h, r)

	if w.Code != http.StatusNoContent {
		t.Errorf("status = %d, want 204", w.Code)
	}
	wantHeader(t, w, "Access-Control-Allow-Origin", origin)
	wantHeader(t, w, "Access-Control-Allow-Methods", "POST")
	wantHeader(t, w, "Access-Control-Allow-Headers", "Content-Type")
	wantHeader(t, w, "Access-Control-Max-Age", "3600")

	r.Header.Set("Origin", "https://evil.example")
	w = serve(h, r)
	if w.Code != http.StatusForbidden {
		t.Errorf("status for another origin = %d, want 403", w.Code)
	}
	wantHeader(t, w, "Access-Control-Allow-Origin", "")
}

func TestAcceptsHTML(t *testing.T) {
	tests := []struct {
		accept string
		want   bool
	}{
		{browserAccept, true},
		{"text/html", true},
		{"application/json, TEXT/HTML;q=0.5", true},
		{"", false},
		{"*/*", false},
		{"text/*", false},
		{"application/json", false},
		{"text/html;q=0", false},
		{"text/html-sandboxed", false},
	}
	for _, tt := range tests {
		r := httptest.NewRequest(http.MethodPost, path, nil)
		r.Header.Set("Accept", tt.accept)
		if got := acceptsHTML(r); got != tt.want {
			t.Errorf("acceptsHTML with %q = %t, want %t", tt.accept, got, tt.want)
		}
	}
}

// The web repository needs a page for each problem, and finds them in the
// contract.
func TestContractListsProblems(t *testing.T) {
	contract, err := os.ReadFile("../../openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	invalid := problemFor(&submission.InvalidError{})
	for _, p := range []*problem{
		errMalformedBody, errOriginNotAllowed, errNotFound, errFormNotFound, errMethodNotAllowed,
		errBodyTooLarge, errUnsupportedMediaType, errQuotaExceeded, errInternal, invalid,
	} {
		if !strings.Contains(string(contract), problemBase+p.name+"\n") {
			t.Errorf("openapi.yaml does not have the problem %s", p.name)
		}
	}
}
