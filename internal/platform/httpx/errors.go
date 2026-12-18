// Package httpx is the only place where domain errors become HTTP responses.
package httpx

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"

	"github.com/danielgtaylor/huma/v2"
)

// Kind classifies a domain error and determines its HTTP status.
type Kind int

// Error kinds.
const (
	KindNotFound Kind = iota + 1
	KindConflict
	KindInvalid
	KindUnavailable
)

// DomainError is a client-safe sentinel error. Declare them in a feature's errors.go.
type DomainError struct {
	Kind Kind
	Msg  string
}

// NewDomainError builds a DomainError.
func NewDomainError(kind Kind, msg string) *DomainError {
	return &DomainError{Kind: kind, Msg: msg}
}

func (e *DomainError) Error() string { return e.Msg }

func (k Kind) status() int {
	switch k {
	case KindNotFound:
		return http.StatusNotFound
	case KindConflict:
		return http.StatusConflict
	case KindInvalid:
		return http.StatusUnprocessableEntity
	case KindUnavailable:
		return http.StatusServiceUnavailable
	}
	return http.StatusInternalServerError
}

func toHuma(ctx context.Context, log *slog.Logger, op Op, err error) error {
	var se huma.StatusError
	if errors.As(err, &se) {
		return se
	}

	var de *DomainError
	if !errors.As(err, &de) {
		log.ErrorContext(ctx, "unhandled error", slog.String("operation_id", op.ID), slog.Any("error", err))
		return huma.Error500InternalServerError("internal server error")
	}
	if !slices.Contains(op.Errors, de) {
		log.ErrorContext(ctx, "undeclared domain error: add it to Op.Errors",
			slog.String("operation_id", op.ID), slog.Any("error", err))
		return huma.Error500InternalServerError("internal server error")
	}
	return huma.NewError(de.Kind.status(), de.Msg)
}
