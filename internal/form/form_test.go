package form

import (
	"slices"
	"testing"
)

func validSettings() Settings {
	return Settings{
		Recipient: "ana@example.com",
		Subject:   "Nuevo mensaje",
		ReturnURL: "https://example.com/gracias",
		Origins:   []string{"https://example.com"},
	}
}

func TestNew(t *testing.T) {
	a, err := New(validSettings())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !a.Active {
		t.Error("the new form is inactive")
	}
	if len(a.ID) != 26 {
		t.Errorf("ID = %q, want a ULID of 26 characters", a.ID)
	}
	b, err := New(validSettings())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if a.ID == b.ID {
		t.Errorf("two forms share the ID %q", a.ID)
	}
}

func TestNewSettings(t *testing.T) {
	tests := []struct {
		name    string
		change  func(*Settings)
		wantErr bool
	}{
		{"valid", func(*Settings) {}, false},
		{"without subject", func(s *Settings) { s.Subject = "" }, false},
		{"custom limit", func(s *Settings) { s.MonthlyLimit = 10 }, false},
		{"local site", func(s *Settings) { s.ReturnURL = "http://localhost:3000/ok" }, false},

		{"no recipient", func(s *Settings) { s.Recipient = "" }, true},
		{"malformed recipient", func(s *Settings) { s.Recipient = "ana" }, true},
		{"recipient with name", func(s *Settings) { s.Recipient = "Ana <ana@example.com>" }, true},
		{"two recipients", func(s *Settings) { s.Recipient = "ana@example.com, eva@example.com" }, true},
		{"recipient with line break", func(s *Settings) { s.Recipient = "ana@example.com\r\nBcc: eva@example.com" }, true},
		{"recipient outside ASCII", func(s *Settings) { s.Recipient = "ana@ñandu.example" }, true},
		{"subject with line break", func(s *Settings) { s.Subject = "Hola\r\nBcc: eva@example.com" }, true},
		{"no return URL", func(s *Settings) { s.ReturnURL = "" }, true},
		{"relative return URL", func(s *Settings) { s.ReturnURL = "/gracias" }, true},
		{"script return URL", func(s *Settings) { s.ReturnURL = "javascript:alert(1)" }, true},
		{"return URL with password", func(s *Settings) { s.ReturnURL = "https://ana:x@example.com" }, true},
		{"return URL without domain", func(s *Settings) { s.ReturnURL = "https:///gracias" }, true},
		{"return URL with line break", func(s *Settings) { s.ReturnURL = "https://example.com/\r\nX: y" }, true},
		{"no origins", func(s *Settings) { s.Origins = nil }, true},
		{"one invalid origin", func(s *Settings) { s.Origins = []string{"https://example.com", "example.com"} }, true},
		{"negative limit", func(s *Settings) { s.MonthlyLimit = -1 }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := validSettings()
			tt.change(&s)
			f, err := New(s)
			if (err != nil) != tt.wantErr {
				t.Fatalf("New error = %v, wantErr %t", err, tt.wantErr)
			}
			if err != nil && f != nil {
				t.Error("New returned a form with an error")
			}
		})
	}
}

func TestNewStoresCanonicalValues(t *testing.T) {
	s := validSettings()
	s.ReturnURL = "https://example.com/página"
	s.Origins = []string{"HTTPS://Example.com:443/"}
	f, err := New(s)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	// Header values such as Location only admit ASCII.
	if want := "https://example.com/p%C3%A1gina"; f.ReturnURL != want {
		t.Errorf("ReturnURL = %q, want %q", f.ReturnURL, want)
	}
	if want := []string{"https://example.com"}; !slices.Equal(f.Origins, want) {
		t.Errorf("Origins = %q, want %q", f.Origins, want)
	}
	if s.Origins[0] != "HTTPS://Example.com:443/" {
		t.Error("New changed the caller's settings")
	}
}
