package form

import (
	"errors"
	"time"
)

// DefaultMonthlyLimit is the number of messages per month that a form accepts
// if its owner does not choose another.
const DefaultMonthlyLimit = 250

// ErrQuotaExceeded means that the form reached its monthly limit.
var ErrQuotaExceeded = errors.New("form: monthly quota exceeded")

// Limit returns the number of messages that the form accepts per month.
func (f *Form) Limit() int {
	if f.MonthlyLimit == 0 {
		return DefaultMonthlyLimit
	}
	return f.MonthlyLimit
}

// Month returns the quota period that contains t, such as 2026-12. Months start
// at midnight UTC.
func Month(t time.Time) string {
	return t.UTC().Format("2006-01")
}

// UntilNextMonth returns the time from t until the quota starts again.
func UntilNextMonth(t time.Time) time.Duration {
	year, month, _ := t.UTC().Date()
	return time.Date(year, month+1, 1, 0, 0, 0, 0, time.UTC).Sub(t)
}
