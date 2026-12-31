package form

import (
	"testing"
	"time"
)

func TestLimit(t *testing.T) {
	tests := []struct {
		monthlyLimit int
		want         int
	}{
		{0, DefaultMonthlyLimit},
		{1, 1},
		{5000, 5000},
	}
	for _, tt := range tests {
		f := &Form{Settings: Settings{MonthlyLimit: tt.monthlyLimit}}
		if got := f.Limit(); got != tt.want {
			t.Errorf("Limit() with MonthlyLimit %d = %d, want %d", tt.monthlyLimit, got, tt.want)
		}
	}
}

func TestQuotaPeriod(t *testing.T) {
	mexico := time.FixedZone("UTC-6", -6*60*60)
	tests := []struct {
		name  string
		now   time.Time
		month string
		until time.Duration
	}{
		{"first instant", time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC), "2026-04", 30 * 24 * time.Hour},
		{"last second", time.Date(2026, 4, 30, 23, 59, 59, 0, time.UTC), "2026-04", time.Second},
		{"end of year", time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC), "2026-12", time.Hour},
		{"leap year", time.Date(2028, 2, 28, 0, 0, 0, 0, time.UTC), "2028-02", 48 * time.Hour},
		// 20:00 on April 30 in UTC-6 is already May 1 in UTC.
		{"other time zone", time.Date(2026, 4, 30, 20, 0, 0, 0, mexico), "2026-05", 30*24*time.Hour + 22*time.Hour},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Month(tt.now); got != tt.month {
				t.Errorf("Month = %q, want %q", got, tt.month)
			}
			if got := UntilNextMonth(tt.now); got != tt.until {
				t.Errorf("UntilNextMonth = %v, want %v", got, tt.until)
			}
		})
	}
}
