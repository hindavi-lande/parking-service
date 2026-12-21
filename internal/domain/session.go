package domain

import "time"

// SessionKind is the type of space a vehicle needs. A standard space cannot be
// used by an electric vehicle unless the driver chooses to.
type SessionKind string

const (
	KindStandard SessionKind = "STANDARD"
	KindEV       SessionKind = "EV"
)

// SessionStatus tells whether a vehicle is still parked.
type SessionStatus string

const (
	SessionActive     SessionStatus = "ACTIVE"
	SessionCheckedOut SessionStatus = "CHECKED_OUT"
)

// Session is one vehicle parked in one lot between check-in and checkout.
type Session struct {
	ID           string
	LotID        string
	Plate        string
	Kind         SessionKind
	Status       SessionStatus
	CheckedInAt  time.Time
	CheckedOutAt *time.Time
}

// ValidateSessionTimes checks that a session's time window can be used to
// price it. A session must have a start time; a nil check-out time means the
// session is still active. When a check-out time is present it must be
// non-zero and must not be before the start. An equal start and check-out is
// accepted as a zero-length stay.
func ValidateSessionTimes(start time.Time, end *time.Time) error {
	if start.IsZero() {
		return &ValidationError{Field: "checkedInAt", Message: "is required"}
	}
	if end == nil {
		return nil
	}
	if end.IsZero() {
		return &ValidationError{Field: "checkedOutAt", Message: "is required"}
	}
	if end.Before(start) {
		return &ValidationError{Field: "checkedOutAt", Message: "must not be before checkedInAt"}
	}
	return nil
}

// ValidateTimes applies ValidateSessionTimes to the session and also requires
// a checked-out session to carry its check-out timestamp.
func (s Session) ValidateTimes() error {
	if err := ValidateSessionTimes(s.CheckedInAt, s.CheckedOutAt); err != nil {
		return err
	}
	if s.Status == SessionCheckedOut && s.CheckedOutAt == nil {
		return &ValidationError{Field: "checkedOutAt", Message: "is required for a checked-out session"}
	}
	return nil
}
