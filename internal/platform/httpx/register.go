package httpx

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"slices"

	"github.com/danielgtaylor/huma/v2"
)

var operationIDPattern = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

// Op describes one HTTP operation. ID is public contract: it names the generated client function.
type Op struct {
	ID      string
	Method  string
	Path    string
	Summary string
	Tag     string
	Status  int
	Errors  []*DomainError
}

func (op Op) validate() error {
	var errs []error
	if !operationIDPattern.MatchString(op.ID) {
		errs = append(errs, fmt.Errorf("operation id %q must be kebab-case, e.g. list-todos", op.ID))
	}
	if op.Method == "" || op.Path == "" {
		errs = append(errs, fmt.Errorf("operation %q: Method and Path are required", op.ID))
	}
	if op.Summary == "" || op.Tag == "" {
		errs = append(errs, fmt.Errorf("operation %q: Summary and Tag are required (they feed FEATURES.md)", op.ID))
	}
	if op.Status == 0 {
		errs = append(errs, fmt.Errorf("operation %q: Status is required, e.g. http.StatusOK", op.ID))
	}
	if slices.Contains(op.Errors, nil) {
		errs = append(errs, fmt.Errorf("operation %q: Errors contains nil", op.ID))
	}
	return errors.Join(errs...)
}

func (op Op) statuses() []int {
	out := make([]int, 0, len(op.Errors)+1)
	out = append(out, http.StatusInternalServerError)
	for _, e := range op.Errors {
		out = append(out, e.Kind.status())
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Register adds an operation to api. Every error fn returns is mapped to problem+json;
// a DomainError that is not listed in op.Errors becomes a logged 500.
func Register[I, O any](api huma.API, log *slog.Logger, op Op, fn func(context.Context, *I) (*O, error)) error {
	if err := op.validate(); err != nil {
		return err
	}
	huma.Register(api, huma.Operation{
		OperationID:   op.ID,
		Method:        op.Method,
		Path:          op.Path,
		Summary:       op.Summary,
		Tags:          []string{op.Tag},
		DefaultStatus: op.Status,
		Errors:        op.statuses(),
	}, func(ctx context.Context, in *I) (*O, error) {
		out, err := fn(ctx, in)
		if err != nil {
			return nil, toHuma(ctx, log, op, err)
		}
		return out, nil
	})
	return nil
}
