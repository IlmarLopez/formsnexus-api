// Package form holds the settings of a form and the rules they impose on the
// messages it receives.
package form

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"strings"
	"unicode"

	"github.com/oklog/ulid/v2"
)

// ErrNotFound means that the form does not exist.
var ErrNotFound = errors.New("form: not found")

// Settings are the values that the owner of a form chooses.
type Settings struct {
	// Recipient is the address that receives the messages.
	Recipient string

	// Subject is the subject of the emails. It is optional.
	Subject string

	// ReturnURL is the page that visitors see after sending the form without
	// JavaScript.
	ReturnURL string

	// Origins are the sites that can send the form, such as
	// https://example.com. A site with and without www is two origins.
	Origins []string

	// MonthlyLimit is the number of messages accepted per calendar month. Zero
	// means DefaultMonthlyLimit.
	MonthlyLimit int
}

// Form is an endpoint that receives messages for one recipient. The zero value
// is an inactive form.
type Form struct {
	ID string
	Settings
	Active bool
}

// New returns an active form with a new ID. It validates s and stores its URLs
// and origins in their canonical form.
func New(s Settings) (*Form, error) {
	s, err := s.normalize()
	if err != nil {
		return nil, err
	}
	id, err := ulid.New(ulid.Now(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("form: generating ID: %w", err)
	}
	return &Form{ID: id.String(), Settings: s, Active: true}, nil
}

// normalize returns a valid copy of s, or an error that names the first invalid
// setting.
func (s Settings) normalize() (Settings, error) {
	// Comparing the result rejects forms such as "Ana <ana@example.com>".
	addr, err := mail.ParseAddress(s.Recipient)
	if err != nil || addr.Address != s.Recipient || !isASCII(s.Recipient) {
		return Settings{}, fmt.Errorf("form: invalid recipient %q", s.Recipient)
	}
	if strings.ContainsFunc(s.Subject, unicode.IsControl) {
		return Settings{}, errors.New("form: the subject has line breaks or control characters")
	}

	returnURL, err := parseWebURL(s.ReturnURL)
	if err != nil {
		return Settings{}, fmt.Errorf("form: invalid return URL %q: %w", s.ReturnURL, err)
	}
	s.ReturnURL = returnURL.String()

	if len(s.Origins) == 0 {
		return Settings{}, errors.New("form: at least one origin is required")
	}
	origins := make([]string, len(s.Origins))
	for i, o := range s.Origins {
		if origins[i], err = normalizeOrigin(o); err != nil {
			return Settings{}, fmt.Errorf("form: invalid origin %q: %w", o, err)
		}
	}
	s.Origins = origins

	if s.MonthlyLimit < 0 {
		return Settings{}, fmt.Errorf("form: negative monthly limit %d", s.MonthlyLimit)
	}
	return s, nil
}

// parseWebURL parses an absolute http or https URL.
func parseWebURL(s string) (*url.URL, error) {
	u, err := url.Parse(s)
	if err != nil {
		// The error of url.Parse repeats the URL, which callers already show.
		return nil, errors.New("malformed URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, errors.New("must start with https:// or http://")
	}
	if u.Hostname() == "" {
		return nil, errors.New("missing domain")
	}
	if u.User != nil {
		return nil, errors.New("must not have a user or password")
	}
	if !isASCII(u.Host) {
		return nil, errors.New("write the domain in Punycode, such as xn--caf-dma.example")
	}
	return u, nil
}

func isASCII(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return r > unicode.MaxASCII })
}
