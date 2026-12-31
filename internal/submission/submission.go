// Package submission holds the rules for the messages that visitors send
// through a form.
package submission

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/mail"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/oklog/ulid/v2"
)

const (
	// MaxFields is the number of fields that a submission can have.
	MaxFields = 50

	// Retention is how long a submission is stored.
	Retention = 30 * 24 * time.Hour
)

// The fields with a special meaning. The rest belong to the owner of the form.
const (
	emailField = "email"
	trapField  = "botcheck"
)

// maxEmailLength is the longest address that SMTP admits, from RFC 5321.
const maxEmailLength = 254

// ErrBot means that a bot filled the trap field, which visitors cannot see.
// Callers should answer as if the submission had been accepted.
var ErrBot = errors.New("submission: sent by a bot")

// Submission is a message that a visitor sent through a form.
type Submission struct {
	ID         string
	FormID     string
	Fields     Fields
	Status     Status
	ReceivedAt time.Time
}

// New returns a submission with a new ID, received at now. It returns ErrBot if
// a bot sent the fields, and an *InvalidError if they break a rule.
func New(formID string, fields Fields, now time.Time) (*Submission, error) {
	if !fields.blank(trapField) {
		return nil, ErrBot
	}
	fields = fields.clean()
	if err := fields.validate(); err != nil {
		return nil, err
	}
	id, err := NewID(now)
	if err != nil {
		return nil, err
	}
	return &Submission{ID: id, FormID: formID, Fields: fields, ReceivedAt: now.UTC()}, nil
}

// NewID returns a unique ID for a submission received at now. IDs sort by time.
func NewID(now time.Time) (string, error) {
	id, err := ulid.New(ulid.Timestamp(now), rand.Reader)
	if err != nil {
		return "", fmt.Errorf("submission: generating ID: %w", err)
	}
	return id.String(), nil
}

// ReplyTo returns the address of the visitor, or an empty string if the form
// did not ask for it.
func (s *Submission) ReplyTo() string {
	return s.Fields.first(emailField)
}

// ExpiresAt returns when the submission is deleted.
func (s *Submission) ExpiresAt() time.Time {
	return s.ReceivedAt.Add(Retention)
}

// Field is an input of a form. It has several values if the visitor can choose
// several options.
type Field struct {
	Name   string
	Values []string
}

// Fields are the inputs of a form, in the order in which they were sent. The
// zero value is ready to use.
type Fields []Field

// Add appends value to the field called name, which it creates if needed.
func (f *Fields) Add(name, value string) {
	i := f.index(name)
	if i < 0 {
		*f = append(*f, Field{Name: name})
		i = len(*f) - 1
	}
	(*f)[i].Values = append((*f)[i].Values, value)
}

func (f Fields) index(name string) int {
	return slices.IndexFunc(f, func(field Field) bool { return field.Name == name })
}

// first returns the first value of the field called name.
func (f Fields) first(name string) string {
	if i := f.index(name); i >= 0 && len(f[i].Values) > 0 {
		return f[i].Values[0]
	}
	return ""
}

// blank reports whether the field called name is missing or only has spaces.
func (f Fields) blank(name string) bool {
	i := f.index(name)
	return i < 0 || f[i].blank()
}

func (f Field) blank() bool {
	return !slices.ContainsFunc(f.Values, func(v string) bool { return strings.TrimSpace(v) != "" })
}

// clean returns a copy of f without the trap field and with the email trimmed.
// It replaces invalid UTF-8, which cannot be stored, instead of losing the
// message.
func (f Fields) clean() Fields {
	var out Fields
	for _, field := range f {
		if field.Name == trapField {
			continue
		}
		name := strings.ToValidUTF8(field.Name, "\uFFFD")
		for _, v := range field.Values {
			v = strings.ToValidUTF8(v, "\uFFFD")
			if name == emailField {
				v = strings.TrimSpace(v)
			}
			out.Add(name, v)
		}
	}
	return out
}

func (f Fields) validate() error {
	var problems []Problem
	if len(f) > MaxFields {
		problems = append(problems, Problem{Detail: fmt.Sprintf("Must have at most %d fields.", MaxFields)})
	}
	if !slices.ContainsFunc(f, func(field Field) bool { return !field.blank() }) {
		problems = append(problems, Problem{Detail: "Must have at least one field with a value."})
	}
	if f.index("") >= 0 {
		problems = append(problems, Problem{Detail: "Every field must have a name."})
	}
	// Browsers send the optional inputs that the visitor leaves empty.
	if !f.blank(emailField) {
		values := f[f.index(emailField)].Values
		if len(values) != 1 || !validEmail(values[0]) {
			problems = append(problems, Problem{Field: emailField, Detail: "Must be a valid email address."})
		}
	}
	if problems != nil {
		return &InvalidError{Problems: problems}
	}
	return nil
}

// validEmail reports whether s can be the Reply-To of an email. It is stricter
// than the standard because an address that SES rejects would block the
// delivery of the message.
func validEmail(s string) bool {
	if len(s) > maxEmailLength || strings.ContainsFunc(s, func(r rune) bool { return r > unicode.MaxASCII }) {
		return false
	}
	// Comparing the result rejects forms such as "Ana <ana@example.com>".
	addr, err := mail.ParseAddress(s)
	if err != nil || addr.Address != s {
		return false
	}
	domain := s[strings.LastIndex(s, "@")+1:]
	return strings.Contains(domain, ".") && !strings.HasPrefix(domain, "[")
}

// Problem is a rule that a submission breaks. Field is empty if the problem is
// not about one field.
type Problem struct {
	Field  string
	Detail string
}

// InvalidError lists everything that is wrong with a submission.
type InvalidError struct {
	Problems []Problem
}

// Error does not include the content of the message, so it is safe to log.
func (e *InvalidError) Error() string {
	details := make([]string, len(e.Problems))
	for i, p := range e.Problems {
		details[i] = strings.TrimSpace(p.Field + " " + p.Detail)
	}
	return "submission: invalid: " + strings.Join(details, " ")
}
