package todo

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

// A Todo is the API representation of a todo item.
type Todo struct {
	ID        int64     `json:"id" minimum:"1"`
	Title     string    `json:"title"`
	Done      bool      `json:"done"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Todos is one page of todos.
type Todos struct {
	Items      []Todo `json:"items" nullable:"false"`
	NextCursor *int64 `json:"nextCursor,omitempty" doc:"Pass as 'after' to fetch the next page. Absent on the last page."`
}

// CreateTodoBody is the request body for create-todo.
type CreateTodoBody struct {
	Title string `json:"title" minLength:"1" maxLength:"200"`
}

// UpdateTodoBody is the request body for update-todo. Omitted fields are unchanged.
type UpdateTodoBody struct {
	Title *string `json:"title,omitempty" minLength:"1" maxLength:"200"`
	Done  *bool   `json:"done,omitempty"`
}

type listInput struct {
	After  int64  `query:"after" minimum:"0" default:"0" doc:"Keyset cursor: return todos with id greater than this."`
	Limit  int32  `query:"limit" minimum:"1" maximum:"100" default:"20"`
	Status string `query:"status" enum:"all,open,done" default:"all"`
}

type listOutput struct{ Body Todos }

type idInput struct {
	ID int64 `path:"id" minimum:"1"`
}

type todoOutput struct{ Body Todo }

type createInput struct{ Body CreateTodoBody }

type updateInput struct {
	ID   int64 `path:"id" minimum:"1"`
	Body UpdateTodoBody
}

type emptyOutput struct{}

type handler struct {
	svc *Service
}

// Register adds the todo operations to api. It must not call svc: a nil svc is passed when rendering OpenAPI.
func Register(api huma.API, svc *Service, log *slog.Logger) error {
	h := &handler{svc: svc}
	return errors.Join(
		httpx.Register(api, log, httpx.Op{
			ID: "list-todos", Method: http.MethodGet, Path: "/todo",
			Summary: "List todos", Tag: "todo", Status: http.StatusOK,
			Errors: nil,
		}, h.list),
		httpx.Register(api, log, httpx.Op{
			ID: "get-todo", Method: http.MethodGet, Path: "/todo/{id}",
			Summary: "Get a todo", Tag: "todo", Status: http.StatusOK,
			Errors: []*httpx.DomainError{ErrNotFound},
		}, h.get),
		httpx.Register(api, log, httpx.Op{
			ID: "create-todo", Method: http.MethodPost, Path: "/todo",
			Summary: "Create a todo", Tag: "todo", Status: http.StatusCreated,
			Errors: []*httpx.DomainError{ErrBlankTitle},
		}, h.create),
		httpx.Register(api, log, httpx.Op{
			ID: "update-todo", Method: http.MethodPatch, Path: "/todo/{id}",
			Summary: "Update a todo", Tag: "todo", Status: http.StatusOK,
			Errors: []*httpx.DomainError{ErrNotFound, ErrBlankTitle},
		}, h.update),
		httpx.Register(api, log, httpx.Op{
			ID: "delete-todo", Method: http.MethodDelete, Path: "/todo/{id}",
			Summary: "Delete a todo", Tag: "todo", Status: http.StatusNoContent,
			Errors: []*httpx.DomainError{ErrNotFound},
		}, h.delete),
	)
}

func (h *handler) list(ctx context.Context, in *listInput) (*listOutput, error) {
	page, err := h.svc.List(ctx, ListInput{After: in.After, Limit: in.Limit, Filter: toFilter(in.Status)})
	if err != nil {
		return nil, err
	}
	items := make([]Todo, 0, len(page.Items))
	for _, t := range page.Items {
		items = append(items, toTodo(t))
	}
	return &listOutput{Body: Todos{Items: items, NextCursor: page.NextCursor}}, nil
}

func (h *handler) get(ctx context.Context, in *idInput) (*todoOutput, error) {
	t, err := h.svc.Get(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	return &todoOutput{Body: toTodo(t)}, nil
}

func (h *handler) create(ctx context.Context, in *createInput) (*todoOutput, error) {
	t, err := h.svc.Create(ctx, in.Body.Title)
	if err != nil {
		return nil, err
	}
	return &todoOutput{Body: toTodo(t)}, nil
}

func (h *handler) update(ctx context.Context, in *updateInput) (*todoOutput, error) {
	t, err := h.svc.Update(ctx, in.ID, UpdateInput{Title: in.Body.Title, Done: in.Body.Done})
	if err != nil {
		return nil, err
	}
	return &todoOutput{Body: toTodo(t)}, nil
}

func (h *handler) delete(ctx context.Context, in *idInput) (*emptyOutput, error) {
	if err := h.svc.Delete(ctx, in.ID); err != nil {
		return nil, err
	}
	return &emptyOutput{}, nil
}

func toFilter(status string) Filter {
	switch status {
	case "open":
		return FilterOpen
	case "done":
		return FilterDone
	default:
		return FilterAll
	}
}

func toTodo(t db.Todo) Todo {
	return Todo{ID: t.ID, Title: t.Title, Done: t.Done, CreatedAt: t.CreatedAt.UTC(), UpdatedAt: t.UpdatedAt.UTC()}
}
