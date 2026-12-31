package infra

import "testing"

func TestParseEnvironment(t *testing.T) {
	tests := []struct {
		name    string
		want    Environment
		wantErr bool
	}{
		{name: "dev", want: Dev},
		{name: "prod", want: Prod},
		{name: "", wantErr: true},
		{name: "PROD", wantErr: true},
		{name: "staging", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseEnvironment(tt.name)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseEnvironment(%q) error = %v, wantErr %t", tt.name, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("ParseEnvironment(%q) = %q, want %q", tt.name, got, tt.want)
			}
		})
	}
}

func TestEnvironment(t *testing.T) {
	tests := []struct {
		env      Environment
		region   string
		resource string
	}{
		{Dev, "us-west-2", "formsnexus-api-dev"},
		{Prod, "us-east-1", "formsnexus-api-prod"},
	}
	for _, tt := range tests {
		t.Run(string(tt.env), func(t *testing.T) {
			if got := tt.env.Region(); got != tt.region {
				t.Errorf("Region() = %q, want %q", got, tt.region)
			}
			if got := tt.env.ResourceName("api"); got != tt.resource {
				t.Errorf("ResourceName(%q) = %q, want %q", "api", got, tt.resource)
			}
		})
	}
}

func TestConfigValidate(t *testing.T) {
	tests := []struct {
		name    string
		cfg     Config
		wantErr bool
	}{
		{"valid", Config{Environment: Dev, AlertEmail: "ana@example.com"}, false},
		{"zero value", Config{}, true},
		{"missing environment", Config{AlertEmail: "ana@example.com"}, true},
		{"missing email", Config{Environment: Dev}, true},
		{"malformed email", Config{Environment: Dev, AlertEmail: "ana"}, true},
		{"email with name", Config{Environment: Dev, AlertEmail: "Ana <ana@example.com>"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.cfg.validate(); (err != nil) != tt.wantErr {
				t.Errorf("validate() error = %v, wantErr %t", err, tt.wantErr)
			}
		})
	}
}
