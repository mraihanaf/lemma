package __name__

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/raipod/lemma/internal/db"
	"github.com/raipod/lemma/internal/platform/httpx"
)

// Item is the API representation of a __name__ item.
type Item struct {
	ID        int64     `json:"id" minimum:"1"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
}

// CreateItemBody is the request body for create-__name__-item.
type CreateItemBody struct {
	Name string `json:"name" minLength:"1" maxLength:"100"`
}

type idInput struct {
	ID int64 `path:"id" minimum:"1"`
}

type createInput struct{ Body CreateItemBody }

type itemOutput struct{ Body Item }

type emptyOutput struct{}

type handler struct {
	svc *Service
}

// Register adds the __name__ operations to api. It must not call svc: a nil svc is passed when rendering OpenAPI.
func Register(api huma.API, svc *Service, log *slog.Logger) error {
	h := &handler{svc: svc}
	return errors.Join(
		httpx.Register(api, log, httpx.Op{
			ID: "create-__name__-item", Method: http.MethodPost, Path: "/__name__",
			Summary: "Create a __name__ item", Tag: "__name__", Status: http.StatusCreated,
			Errors: nil,
		}, h.create),
		httpx.Register(api, log, httpx.Op{
			ID: "get-__name__-item", Method: http.MethodGet, Path: "/__name__/{id}",
			Summary: "Get a __name__ item", Tag: "__name__", Status: http.StatusOK,
			Errors: []*httpx.DomainError{ErrNotFound},
		}, h.get),
		httpx.Register(api, log, httpx.Op{
			ID: "delete-__name__-item", Method: http.MethodDelete, Path: "/__name__/{id}",
			Summary: "Delete a __name__ item", Tag: "__name__", Status: http.StatusNoContent,
			Errors: []*httpx.DomainError{ErrNotFound},
		}, h.delete),
	)
}

func (h *handler) create(ctx context.Context, in *createInput) (*itemOutput, error) {
	it, err := h.svc.Create(ctx, in.Body.Name)
	if err != nil {
		return nil, err
	}
	return &itemOutput{Body: toItem(it)}, nil
}

func (h *handler) get(ctx context.Context, in *idInput) (*itemOutput, error) {
	it, err := h.svc.Get(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	return &itemOutput{Body: toItem(it)}, nil
}

func (h *handler) delete(ctx context.Context, in *idInput) (*emptyOutput, error) {
	if err := h.svc.Delete(ctx, in.ID); err != nil {
		return nil, err
	}
	return &emptyOutput{}, nil
}

func toItem(it db.__Entity__) Item {
	return Item{ID: it.ID, Name: it.Name, CreatedAt: it.CreatedAt.UTC()}
}
