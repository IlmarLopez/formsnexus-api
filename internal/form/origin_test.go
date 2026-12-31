package form

import "testing"

func TestAllowsOrigin(t *testing.T) {
	f := &Form{Settings: Settings{Origins: []string{"https://example.com", "http://localhost:3000"}}}
	tests := []struct {
		origin string
		want   bool
	}{
		{"https://example.com", true},
		{"http://localhost:3000", true},
		{"", true}, // Not a browser.

		{"null", false},
		{"http://example.com", false},
		{"https://www.example.com", false},
		{"https://example.com:8443", false},
		{"https://example.com.evil.example", false},
		{"https://evil.example/https://example.com", false},
		{"http://localhost", false},
	}
	for _, tt := range tests {
		t.Run(tt.origin, func(t *testing.T) {
			if got := f.AllowsOrigin(tt.origin); got != tt.want {
				t.Errorf("AllowsOrigin(%q) = %t, want %t", tt.origin, got, tt.want)
			}
		})
	}
}

func TestNormalizeOrigin(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{in: "https://example.com", want: "https://example.com"},
		{in: "https://example.com/", want: "https://example.com"},
		{in: "HTTPS://Example.COM", want: "https://example.com"},
		{in: "https://example.com:443", want: "https://example.com"},
		{in: "http://example.com:80", want: "http://example.com"},
		{in: "http://example.com:443", want: "http://example.com:443"},
		{in: "https://example.com:8443", want: "https://example.com:8443"},
		{in: "https://example.com:", want: "https://example.com"},
		{in: "http://[::1]:3000", want: "http://[::1]:3000"},

		{in: "", wantErr: true},
		{in: "null", wantErr: true},
		{in: "*", wantErr: true},
		{in: "example.com", wantErr: true},
		{in: "https://*.example.com", wantErr: true},
		{in: "https://example.com/contacto", wantErr: true},
		{in: "https://example.com?a=b", wantErr: true},
		{in: "https://example.com#a", wantErr: true},
		{in: "https://ñandu.example", wantErr: true},
		{in: "ftp://example.com", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := normalizeOrigin(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("normalizeOrigin(%q) error = %v, wantErr %t", tt.in, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("normalizeOrigin(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
