package health

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/raipod/lemma/internal/platform/httpx"
)

// A Health is the API representation of the service's readiness.
type Health struct {
	Status Status            `json:"status" enum:"ok"`
	Checks map[string]Status `json:"checks" doc:"Result per dependency, e.g. postgres, redis."`
}

type healthOutput struct{ Body Health }

type handler struct {
	svc *Service
}

// Register adds the health operation to api. It must not call svc: a nil svc is passed when rendering OpenAPI.
func Register(api huma.API, svc *Service, log *slog.Logger) error {
	h := &handler{svc: svc}
	return httpx.Register(api, log, httpx.Op{
		ID: "get-health", Method: http.MethodGet, Path: "/health",
		Summary: "Check readiness of the API and its dependencies", Tag: "health", Status: http.StatusOK,
		Errors: []*httpx.DomainError{ErrUnavailable},
	}, h.get)
}

func (h *handler) get(ctx context.Context, _ *struct{}) (*healthOutput, error) {
	report, err := h.svc.Check(ctx)
	if err != nil {
		return nil, err
	}
	return &healthOutput{Body: Health{Status: StatusOK, Checks: report}}, nil
}
