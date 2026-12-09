package envvars

import (
	"errors"
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	tests := []struct {
		key, value string
		ok         bool
	}{
		{"DATABASE_URL", "postgres://x", true},
		{"_PRIVATE", "1", true},
		{"lower_case_ok", "1", true},
		{"1STARTS_WITH_DIGIT", "x", false},
		{"HAS-DASH", "x", false},
		{"", "x", false},
		{"PORT", "3000", false},
		{"MULTILINE", "a\nb", false},
		{"TOO_BIG", strings.Repeat("x", maxValueSize+1), false},
	}
	for _, tt := range tests {
		err := Validate(tt.key, tt.value)
		if tt.ok && err != nil {
			t.Errorf("Validate(%q) unexpected error: %v", tt.key, err)
		}
		if !tt.ok && !errors.Is(err, ErrInvalid) {
			t.Errorf("Validate(%q) = %v, want ErrInvalid", tt.key, err)
		}
	}
}