package domain

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

func validateText(field, value string, min, max int, trimRequired bool) error {
	if !utf8.ValidString(value) {
		return &FieldError{Field: field, Reason: "must be valid UTF-8"}
	}
	length := utf8.RuneCountInString(value)
	if trimRequired && strings.TrimSpace(value) == "" {
		return &FieldError{Field: field, Reason: "must not be blank"}
	}
	if length < min || length > max {
		return &FieldError{Field: field, Reason: fmt.Sprintf("length must be between %d and %d characters", min, max)}
	}
	return nil
}

// ValidateTitle validates a title according to the public schema constraint.
func ValidateTitle(value string) error { return validateText("title", value, 1, 200, true) }

// ValidateShortDescription validates an optional Epic short description.
func ValidateShortDescription(value *string) error {
	if value == nil {
		return nil
	}
	if err := validateText("short_description", *value, 0, 500, false); err != nil {
		return err
	}
	return nil
}

// ValidateDescription validates a Backlog description.
func ValidateDescription(value string) error {
	return validateText("description", value, 0, 65536, false)
}

// ValidateActor validates actor, assignee, and created_by identifiers.
func ValidateActor(field, value string) error { return validateText(field, value, 1, 128, true) }

// ValidateComment validates a plain-text comment body.
func ValidateComment(value string) error { return validateText("body", value, 1, 65536, true) }

// ValidateReason validates an optional lifecycle reason.
func ValidateReason(value *string) error {
	if value == nil {
		return nil
	}
	return validateText("reason", *value, 0, 2000, false)
}

// ValidateID validates a canonical positive local database identifier.
func ValidateID(field string, value int64) error {
	if value <= 0 {
		return &FieldError{Field: field, Reason: "must be a positive integer"}
	}
	return nil
}
