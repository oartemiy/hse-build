package domain

import (
	"errors"
	"fmt"
)

// Доменные ошибки. Домен не знает, в какие коды ответа они превратятся:
// это решает транспортный слой (internal/adapters/primary/httpapi).
var (
	ErrNotFound   = errors.New("not found")
	ErrValidation = errors.New("validation error")
)

// ValidationError описывает, какой инвариант нарушен.
type ValidationError struct {
	Field  string
	Reason string
}

func (e *ValidationError) Error() string { return fmt.Sprintf("invalid %s: %s", e.Field, e.Reason) }

// Is позволяет писать errors.Is(err, domain.ErrValidation).
func (e *ValidationError) Is(target error) bool { return target == ErrValidation }

func invalid(field, reason string) error { return &ValidationError{Field: field, Reason: reason} }
