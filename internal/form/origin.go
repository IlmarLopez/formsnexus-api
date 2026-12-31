package form

import (
	"errors"
	"slices"
	"strings"
)

// AllowsOrigin reports whether a request with the given Origin header can send
// messages to the form.
//
// An empty origin is allowed. Browsers always send the header when they post a
// form, and any other client could forge it. The quota covers those clients.
func (f *Form) AllowsOrigin(origin string) bool {
	return origin == "" || slices.Contains(f.Origins, origin)
}

// normalizeOrigin returns s as browsers write it in the Origin header: in lower
// case, without the default port and without a path.
func normalizeOrigin(s string) (string, error) {
	u, err := parseWebURL(s)
	if err != nil {
		return "", err
	}
	if (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("must be only the scheme and the domain, such as https://example.com")
	}
	if strings.Contains(u.Host, "*") {
		return "", errors.New("wildcards are not supported")
	}

	defaultPort := ":443"
	if u.Scheme == "http" {
		defaultPort = ":80"
	}
	host := strings.TrimSuffix(strings.ToLower(u.Host), defaultPort)
	return u.Scheme + "://" + strings.TrimSuffix(host, ":"), nil
}
