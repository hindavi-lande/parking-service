package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/techverito/parking-service/internal/domain"
)

func TestSessionValidateTimeRange(t *testing.T) {
	checkedInAt := time.Date(2026, time.November, 17, 9, 0, 0, 0, time.UTC)
	earlier := checkedInAt.Add(-time.Minute)
	later := checkedInAt.Add(time.Hour)
	same := checkedInAt

	cases := []struct {
		name        string
		session     domain.Session
		field       string
		wantMessage string
		wantValid   bool
	}{
		{
			name:      "end after start is valid",
			session:   domain.Session{CheckedInAt: checkedInAt, CheckedOutAt: &later},
			wantValid: true,
		},
		{
			name:        "end before start is rejected",
			session:     domain.Session{CheckedInAt: checkedInAt, CheckedOutAt: &earlier},
			field:       "checkedOutAt",
			wantMessage: "before",
		},
		{
			name:      "end equal to start is valid",
			session:   domain.Session{CheckedInAt: checkedInAt, CheckedOutAt: &same},
			wantValid: true,
		},
		{
			name:        "missing start is rejected",
			session:     domain.Session{CheckedOutAt: &later},
			field:       "checkedInAt",
			wantMessage: "required",
		},
		{
			name:      "missing end is valid for an active session",
			session:   domain.Session{CheckedInAt: checkedInAt},
			wantValid: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.session.ValidateTimeRange()

			if tc.wantValid {
				if err != nil {
					t.Fatalf("ValidateTimeRange() = %v, want nil", err)
				}
				return
			}

			var validation *domain.ValidationError
			if !errors.As(err, &validation) {
				t.Fatalf("error = %v, want a ValidationError", err)
			}
			if validation.Field != tc.field {
				t.Errorf("field = %q, want %q", validation.Field, tc.field)
			}
			if validation.Message == "" {
				t.Error("message is empty, want a useful message")
			}
			if !strings.Contains(validation.Message, tc.wantMessage) {
				t.Errorf("message = %q, want it to contain %q", validation.Message, tc.wantMessage)
			}
		})
	}
}
