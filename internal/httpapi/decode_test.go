package httpapi

import (
	"errors"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/IlmarLopez/formsnexus-api/internal/submission"
)

// multipartBody joins lines as multipart/form-data requires.
func multipartBody(lines ...string) string {
	return strings.Join(lines, "\r\n") + "\r\n"
}

func TestDecodeFields(t *testing.T) {
	// The order is not alphabetical, to check that it is kept.
	want := submission.Fields{
		{Name: "name", Values: []string{"Ana Ñu"}},
		{Name: "email", Values: []string{""}},
		{Name: "day", Values: []string{"1", "2"}},
	}
	tests := []struct {
		name        string
		contentType string
		body        string
		want        submission.Fields
	}{
		{"JSON", jsonType, `{"name": "Ana Ñu", "email": "", "day": ["1", "2"]}`, want},
		{"JSON with charset", "application/json; charset=utf-8", `{"name": "Ana \u00d1u", "email": null, "day": [1, 2]}`, want},
		{"JSON scalars", jsonType, `{"a": 1.50, "b": 12345678901234567890, "c": true, "d": [false, null]}`, submission.Fields{
			{Name: "a", Values: []string{"1.50"}},
			{Name: "b", Values: []string{"12345678901234567890"}},
			{Name: "c", Values: []string{"true"}},
			{Name: "d", Values: []string{"false", ""}},
		}},
		{"empty JSON object", jsonType, `{}`, nil},
		{"URL encoded", formType, "name=Ana+%C3%91u&email=&day=1&day=2", want},
		{"URL encoded with odd separators", formType, "&name=Ana+%C3%91u&&email&day=1&day=2&", want},
		{"URL encoded with equals sign", formType, "a=b=c", submission.Fields{{Name: "a", Values: []string{"b=c"}}}},
		{"empty form", formType, "", nil},
		{"multipart", multipartType, multipartBody(
			"--X", `Content-Disposition: form-data; name="name"`, "", "Ana Ñu",
			"--X", `Content-Disposition: form-data; name="email"`, "", "",
			"--X", `Content-Disposition: form-data; name="day"`, "", "1",
			"--X", `Content-Disposition: form-data; name="day"`, "", "2",
			"--X--"), want},
		{"multipart with empty file input", multipartType, multipartBody(
			"--X", `Content-Disposition: form-data; name="cv"; filename=""`, "Content-Type: application/octet-stream", "", "",
			"--X--"), submission.Fields{{Name: "cv", Values: []string{""}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := decodeFields(httptest.NewRecorder(), post(tt.contentType, tt.body))
			if err != nil {
				t.Fatalf("decodeFields: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("decodeFields = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDecodeFieldsErrors(t *testing.T) {
	file := multipartBody(
		"--X", `Content-Disposition: form-data; name="cv"; filename="cv.pdf"`, "", "data",
		"--X--")
	tests := []struct {
		name        string
		contentType string
		body        string
		want        error // Nil if the error is about a field.
	}{
		{"empty JSON", jsonType, "", errMalformedBody},
		{"JSON list", jsonType, `["a"]`, errMalformedBody},
		{"JSON string", jsonType, `"a"`, errMalformedBody},
		{"JSON null", jsonType, `null`, errMalformedBody},
		{"open JSON object", jsonType, `{"a": "b"`, errMalformedBody},
		{"open JSON list", jsonType, `{"a": ["b"`, errMalformedBody},
		{"JSON without value", jsonType, `{"a"}`, errMalformedBody},
		{"JSON with numeric name", jsonType, `{1: "a"}`, errMalformedBody},
		{"JSON with more data", jsonType, `{"a": "b"} {}`, errMalformedBody},
		{"nested JSON object", jsonType, `{"a": {"b": "c"}}`, nil},
		{"nested JSON list", jsonType, `{"a": [["b"]]}`, nil},
		{"malformed name", formType, "%zz=a", errMalformedBody},
		{"malformed value", formType, "a=%zz", errMalformedBody},
		{"multipart without boundary", "multipart/form-data", "--X--", errMalformedBody},
		{"open multipart", multipartType, multipartBody("--X", `Content-Disposition: form-data; name="a"`, "", "b"), errMalformedBody},
		{"file", multipartType, file, nil},
		{"malformed type", "application/json; charset", `{}`, errUnsupportedMediaType},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := decodeFields(httptest.NewRecorder(), post(tt.contentType, tt.body))
			var invalid *submission.InvalidError
			if tt.want == nil && !errors.As(err, &invalid) {
				t.Errorf("error = %v, want an *InvalidError", err)
			}
			if tt.want != nil && !errors.Is(err, tt.want) {
				t.Errorf("error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestBodyLimit(t *testing.T) {
	largest := "text=" + strings.Repeat("a", maxBodyBytes-len("text="))
	if _, err := decodeFields(httptest.NewRecorder(), post(formType, largest)); err != nil {
		t.Errorf("a body of 32 KB fails: %v", err)
	}
	if _, err := decodeFields(httptest.NewRecorder(), post(formType, largest+"a")); !errors.Is(err, errBodyTooLarge) {
		t.Errorf("error with one more byte = %v, want %v", err, errBodyTooLarge)
	}
}
