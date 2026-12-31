package submission

import "testing"

func TestStatusNames(t *testing.T) {
	for s, want := range map[Status]string{
		Received: "received", Sent: "sent", Delivered: "delivered", Bounced: "bounced",
	} {
		if got := s.String(); got != want {
			t.Errorf("String() = %q, want %q", got, want)
		}
		got, err := ParseStatus(want)
		if err != nil || got != s {
			t.Errorf("ParseStatus(%q) = %v, %v, want %v", want, got, err, s)
		}
	}
	for _, name := range []string{"", "Sent", "opened"} {
		if _, err := ParseStatus(name); err == nil {
			t.Errorf("ParseStatus(%q) succeeded, want an error", name)
		}
	}
	for _, s := range []Status{-1, Bounced + 1} {
		if got := s.String(); got == "" {
			t.Errorf("String() of the invalid status %d is empty", int(s))
		}
	}
}

func TestCanBecome(t *testing.T) {
	tests := []struct {
		from, to Status
		want     bool
	}{
		{Received, Sent, true},
		{Received, Delivered, true}, // The event arrived before we stored Sent.
		{Received, Bounced, true},
		{Sent, Delivered, true},
		{Sent, Bounced, true},
		{Delivered, Bounced, true},

		{Sent, Sent, false},
		{Sent, Received, false},
		{Delivered, Sent, false},
		{Bounced, Sent, false},
		{Bounced, Delivered, false},
	}
	for _, tt := range tests {
		if got := tt.from.CanBecome(tt.to); got != tt.want {
			t.Errorf("%v.CanBecome(%v) = %t, want %t", tt.from, tt.to, got, tt.want)
		}
	}
}
