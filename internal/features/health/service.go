package health

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
)

// Check is one named dependency probe.
type Check struct {
	Name string
	Ping func(context.Context) error
}

// Status is the result of one check.
type Status string

// Check results.
const (
	StatusOK   Status = "ok"
	StatusDown Status = "down"
)

// Report maps each check name to its result.
type Report map[string]Status

// Service runs the dependency checks.
type Service struct {
	checks []Check
	log    *slog.Logger
}

// NewService wires a Service.
func NewService(log *slog.Logger, checks ...Check) *Service {
	return &Service{checks: slices.Clone(checks), log: log}
}

// Check runs every probe. It returns the full report, and ErrUnavailable if any probe failed.
func (s *Service) Check(ctx context.Context) (Report, error) {
	report := make(Report, len(s.checks))
	var errs []error
	for _, c := range s.checks {
		if err := c.Ping(ctx); err != nil {
			s.log.WarnContext(ctx, "health check failed", slog.String("check", c.Name), slog.Any("error", err))
			report[c.Name] = StatusDown
			errs = append(errs, fmt.Errorf("%s: %w", c.Name, err))
			continue
		}
		report[c.Name] = StatusOK
	}
	if len(errs) > 0 {
		return report, fmt.Errorf("health: %w: %w", ErrUnavailable, errors.Join(errs...))
	}
	return report, nil
}
