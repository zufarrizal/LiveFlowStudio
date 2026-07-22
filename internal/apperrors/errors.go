package apperrors

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
)

type Kind string

const (
	Configuration Kind = "configuration"
	Temporary     Kind = "temporary"
	Permanent     Kind = "permanent"
	Cancelled     Kind = "cancelled"
)

type Error struct {
	Kind      Kind
	Operation string
	Err       error
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	detail := "operation failed"
	if e.Err != nil {
		detail = e.Err.Error()
	}
	if operation := strings.TrimSpace(e.Operation); operation != "" {
		detail = operation + ": " + detail
	}
	return label(e.Kind) + " error: " + detail
}

func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func Wrap(kind Kind, operation string, err error) error {
	if err == nil {
		return nil
	}
	return &Error{Kind: kind, Operation: strings.TrimSpace(operation), Err: err}
}

func KindOf(err error) Kind {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.Canceled) {
		return Cancelled
	}
	var classified *Error
	if errors.As(err, &classified) && classified.Kind != "" {
		return classified.Kind
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return Temporary
	}
	var networkError net.Error
	if errors.As(err, &networkError) && (networkError.Timeout() || networkError.Temporary()) {
		return Temporary
	}
	return Permanent
}

func Retryable(err error) bool {
	return KindOf(err) == Temporary
}

func Describe(err error) string {
	if err == nil {
		return ""
	}
	var classified *Error
	if errors.As(err, &classified) {
		return err.Error()
	}
	return fmt.Sprintf("%s error: %s", label(KindOf(err)), err)
}

func label(kind Kind) string {
	switch kind {
	case Configuration:
		return "Configuration"
	case Temporary:
		return "Temporary"
	case Cancelled:
		return "Cancelled"
	default:
		return "Permanent"
	}
}
