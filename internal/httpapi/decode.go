package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/IlmarLopez/formsnexus-api/internal/submission"
)

// maxBodyBytes is the size of the largest body that the API reads.
const maxBodyBytes = 32 << 10

// decodeFields reads the fields in the body of r, in the order in which they
// were sent.
func decodeFields(w http.ResponseWriter, r *http.Request) (submission.Fields, error) {
	mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		return nil, errUnsupportedMediaType
	}
	var decode func([]byte) (submission.Fields, error)
	switch mediaType {
	case "application/json":
		decode = decodeJSON
	case "application/x-www-form-urlencoded":
		decode = decodeURLEncoded
	case "multipart/form-data":
		decode = func(body []byte) (submission.Fields, error) {
			return decodeMultipart(body, params["boundary"])
		}
	default:
		return nil, errUnsupportedMediaType
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return nil, errBodyTooLarge
	}
	if err != nil {
		return nil, errMalformedBody
	}
	return decode(body)
}

// decodeJSON decodes an object. It reads it token by token because a map would
// lose the order of the fields.
func decodeJSON(body []byte) (submission.Fields, error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber() // Keeps numbers as the visitor wrote them.

	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, errMalformedBody
	}
	var fields submission.Fields
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil, errMalformedBody
		}
		name, ok := t.(string)
		if !ok {
			return nil, errMalformedBody
		}
		if err := decodeJSONField(dec, name, &fields); err != nil {
			return nil, err
		}
	}
	if _, err := dec.Token(); err != nil { // The closing brace.
		return nil, errMalformedBody
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errMalformedBody
	}
	return fields, nil
}

// decodeJSONField adds to fields the next value of dec, which is a scalar or a
// list of scalars.
func decodeJSONField(dec *json.Decoder, name string, fields *submission.Fields) error {
	t, err := dec.Token()
	if err != nil {
		return errMalformedBody
	}
	if t != json.Delim('[') {
		return addJSONScalar(fields, name, t)
	}
	for dec.More() {
		if t, err = dec.Token(); err != nil {
			return errMalformedBody
		}
		if err := addJSONScalar(fields, name, t); err != nil {
			return err
		}
	}
	if _, err := dec.Token(); err != nil { // The closing bracket.
		return errMalformedBody
	}
	return nil
}

func addJSONScalar(fields *submission.Fields, name string, t json.Token) error {
	switch v := t.(type) {
	case nil:
		fields.Add(name, "")
	case string:
		fields.Add(name, v)
	case bool:
		fields.Add(name, strconv.FormatBool(v))
	case json.Number:
		fields.Add(name, v.String())
	default:
		return invalidField(name, "Must be a text, a number, a boolean, or a list of them.")
	}
	return nil
}

// decodeURLEncoded does not use url.ParseQuery because it loses the order of
// the fields.
func decodeURLEncoded(body []byte) (submission.Fields, error) {
	var fields submission.Fields
	for pair := range strings.SplitSeq(string(body), "&") {
		if pair == "" {
			continue
		}
		rawName, rawValue, _ := strings.Cut(pair, "=")
		name, err := url.QueryUnescape(rawName)
		if err != nil {
			return nil, errMalformedBody
		}
		value, err := url.QueryUnescape(rawValue)
		if err != nil {
			return nil, errMalformedBody
		}
		fields.Add(name, value)
	}
	return fields, nil
}

func decodeMultipart(body []byte, boundary string) (submission.Fields, error) {
	if boundary == "" {
		return nil, errMalformedBody
	}
	var fields submission.Fields
	reader := multipart.NewReader(bytes.NewReader(body), boundary)
	for {
		part, err := reader.NextPart()
		// A truncated body returns an error that wraps io.EOF, so errors.Is
		// would take it for a complete one.
		if err == io.EOF { //nolint:errorlint
			return fields, nil
		}
		if err != nil {
			return nil, errMalformedBody
		}
		// Browsers send a file input that was left empty without a file name.
		if part.FileName() != "" {
			return nil, invalidField(part.FormName(), "Files are not supported.")
		}
		value, err := io.ReadAll(part)
		if err != nil {
			return nil, errMalformedBody
		}
		fields.Add(part.FormName(), string(value))
	}
}

func invalidField(name, detail string) error {
	return &submission.InvalidError{Problems: []submission.Problem{{Field: name, Detail: detail}}}
}
