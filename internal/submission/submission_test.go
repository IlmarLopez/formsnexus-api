package submission

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 31, 18, 30, 0, 0, time.UTC)

// fields builds Fields from pairs of name and value.
func fields(pairs ...string) Fields {
	var f Fields
	for i := 0; i < len(pairs); i += 2 {
		f.Add(pairs[i], pairs[i+1])
	}
	return f
}

func numbered(n int) Fields {
	var f Fields
	for i := range n {
		f.Add(fmt.Sprintf("field%d", i), "x")
	}
	return f
}

func TestNew(t *testing.T) {
	in := fields("name", "Ana", "email", " ana@example.com ", "topic", "a", "topic", "b", "botcheck", "")
	s, err := New("01JG8Z", in, now.In(time.FixedZone("UTC-6", -6*60*60)))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	want := Fields{
		{Name: "name", Values: []string{"Ana"}},
		{Name: "email", Values: []string{"ana@example.com"}},
		{Name: "topic", Values: []string{"a", "b"}},
	}
	if !reflect.DeepEqual(s.Fields, want) {
		t.Errorf("Fields = %q, want %q", s.Fields, want)
	}
	if s.FormID != "01JG8Z" {
		t.Errorf("FormID = %q, want 01JG8Z", s.FormID)
	}
	if s.Status != Received {
		t.Errorf("Status = %v, want %v", s.Status, Received)
	}
	if got := s.ReplyTo(); got != "ana@example.com" {
		t.Errorf("ReplyTo() = %q, want ana@example.com", got)
	}
	if s.ReceivedAt != now {
		t.Errorf("ReceivedAt = %v, want %v", s.ReceivedAt, now)
	}
	if want := now.AddDate(0, 0, 30); !s.ExpiresAt().Equal(want) {
		t.Errorf("ExpiresAt() = %v, want %v", s.ExpiresAt(), want)
	}
	if in.first("email") != " ana@example.com " || in.index("botcheck") < 0 {
		t.Error("New changed the caller's fields")
	}
}

func TestNewValidation(t *testing.T) {
	email := []Problem{{Field: "email", Detail: "Must be a valid email address."}}
	empty := []Problem{{Detail: "Must have at least one field with a value."}}
	tests := []struct {
		name   string
		fields Fields
		want   []Problem
	}{
		{"one field", fields("text", "Hola"), nil},
		{"blank optional email", fields("text", "Hola", "email", " "), nil},
		{"email with plus", fields("email", "ana+web@mail.example.com"), nil},
		{"other fields can look like emails", fields("Email", "x", "correo", "y"), nil},
		{"most fields", numbered(MaxFields), nil},
		{"trap does not count", append(numbered(MaxFields), Field{Name: "botcheck", Values: []string{""}}), nil},
		{"many values in one field", fields(strings.Split(strings.Repeat("a,b,", 60)+"a,b", ",")...), nil},

		{"nothing", nil, empty},
		{"only blanks", fields("name", "", "text", "  \n"), empty},
		{"only an empty trap", fields("botcheck", ""), empty},
		{"too many fields", numbered(MaxFields + 1), []Problem{{Detail: "Must have at most 50 fields."}}},
		{"field without name", fields("", "x"), []Problem{{Detail: "Every field must have a name."}}},
		{"malformed email", fields("email", "ana"), email},
		{"email without domain suffix", fields("email", "ana@gmail"), email},
		{"email with IP address", fields("email", "ana@[192.0.2.1]"), email},
		{"email with name", fields("email", "Ana <ana@example.com>"), email},
		{"email outside ASCII", fields("email", "ana@ñandu.example"), email},
		{"email with header injection", fields("email", "ana@example.com\r\nBcc: eva@example.com"), email},
		{"two emails", fields("email", "ana@example.com", "email", "eva@example.com"), email},
		{"long email", fields("email", strings.Repeat("a", 243)+"@example.com"), email},
		{"several problems", append(numbered(MaxFields), fields("email", "ana")...), []Problem{
			{Detail: "Must have at most 50 fields."}, email[0],
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := New("01JG8Z", tt.fields, now)
			if tt.want == nil {
				if err != nil {
					t.Fatalf("New: %v", err)
				}
				return
			}
			var invalid *InvalidError
			if !errors.As(err, &invalid) {
				t.Fatalf("New error = %v, want an *InvalidError", err)
			}
			if !reflect.DeepEqual(invalid.Problems, tt.want) {
				t.Errorf("Problems = %+v, want %+v", invalid.Problems, tt.want)
			}
			if s != nil {
				t.Error("New returned a submission with an error")
			}
		})
	}
}

func TestNewBot(t *testing.T) {
	for _, f := range []Fields{
		fields("text", "Hola", "botcheck", "on"),
		fields("email", "invalid", "botcheck", "x"), // The trap comes before validation.
		fields("botcheck", "", "botcheck", "x"),
	} {
		if _, err := New("01JG8Z", f, now); !errors.Is(err, ErrBot) {
			t.Errorf("New(%q) error = %v, want %v", f, err, ErrBot)
		}
	}
}

func TestNewReplacesInvalidUTF8(t *testing.T) {
	s, err := New("01JG8Z", fields("a\xffo", "ma\xf1ana"), now)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if want := fields("a\uFFFDo", "ma\uFFFDana"); !reflect.DeepEqual(s.Fields, want) {
		t.Errorf("Fields = %q, want %q", s.Fields, want)
	}
}

func TestInvalidErrorHidesContent(t *testing.T) {
	_, err := New("01JG8Z", fields("email", "secret-value"), now)
	if err == nil {
		t.Fatal("New succeeded, want an error")
	}
	if strings.Contains(err.Error(), "secret-value") {
		t.Errorf("the error shows what the visitor wrote: %v", err)
	}
}

func TestNewID(t *testing.T) {
	first, err := NewID(now)
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	later, err := NewID(now.Add(time.Millisecond))
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	if first >= later {
		t.Errorf("IDs do not sort by time: %q, %q", first, later)
	}
	if again, err := NewID(now); err != nil || again == first {
		t.Errorf("NewID repeated %q (error %v)", first, err)
	}
}
