package submission

import "fmt"

// Status is how far the delivery of a submission has come. The zero value is
// Received.
type Status int

// The statuses, in the order in which they happen.
const (
	Received  Status = iota // Stored, but not emailed yet.
	Sent                    // Accepted by the email service.
	Delivered               // Accepted by the recipient's mail server.
	Bounced                 // Rejected by the recipient's mail server.
)

var statusNames = [...]string{
	Received:  "received",
	Sent:      "sent",
	Delivered: "delivered",
	Bounced:   "bounced",
}

// ParseStatus returns the status whose String is name.
func ParseStatus(name string) (Status, error) {
	for s, n := range statusNames {
		if n == name {
			return Status(s), nil
		}
	}
	return Received, fmt.Errorf("submission: unknown status %q", name)
}

// String returns the name of the status, such as delivered.
func (s Status) String() string {
	if s < 0 || int(s) >= len(statusNames) {
		return fmt.Sprintf("Status(%d)", int(s))
	}
	return statusNames[s]
}

// CanBecome reports whether a submission can go from s to next. A status only
// moves forward, because the delivery events can arrive late or repeated. A
// delivered message can still bounce: some servers reject it after accepting it.
func (s Status) CanBecome(next Status) bool {
	return next > s
}
