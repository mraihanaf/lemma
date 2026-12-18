package todo

import (
	"context"
	"fmt"
	"strings"

	"github.com/raipod/lemma/internal/db"
	"github.com/raipod/lemma/internal/platform/postgres"
	rediscache "github.com/raipod/lemma/internal/platform/redis"
)

// Service holds the todo business logic.
type Service struct {
	q     db.Querier
	cache *rediscache.Cache[db.Todo]
}

// NewService wires a Service.
func NewService(q db.Querier, cache *rediscache.Cache[db.Todo]) *Service {
	return &Service{q: q, cache: cache}
}

// Filter selects todos by completion.
type Filter int

// Filters.
const (
	FilterAll Filter = iota + 1
	FilterOpen
	FilterDone
)

// ListInput selects one keyset-paginated page.
type ListInput struct {
	After  int64
	Limit  int32
	Filter Filter
}

// UpdateInput holds optional changes; nil fields are left untouched.
type UpdateInput struct {
	Title *string
	Done  *bool
}

// Page is one keyset-paginated page of todos.
type Page struct {
	Items      []db.Todo
	NextCursor *int64
}

// Create inserts a todo.
func (s *Service) Create(ctx context.Context, title string) (db.Todo, error) {
	title, err := normalizeTitle(title)
	if err != nil {
		return db.Todo{}, fmt.Errorf("create todo: %w", err)
	}
	t, err := s.q.CreateTodo(ctx, title)
	if err != nil {
		return db.Todo{}, fmt.Errorf("create todo: %w", err)
	}
	return t, nil
}

// Get returns a todo, preferring the cache.
func (s *Service) Get(ctx context.Context, id int64) (db.Todo, error) {
	return s.cache.GetOrLoad(ctx, todoKey(id), func(ctx context.Context) (db.Todo, error) {
		t, err := s.q.GetTodo(ctx, id)
		if postgres.IsNotFound(err) {
			return db.Todo{}, fmt.Errorf("get todo %d: %w", id, ErrNotFound)
		}
		if err != nil {
			return db.Todo{}, fmt.Errorf("get todo %d: %w", id, err)
		}
		return t, nil
	})
}

// List returns up to in.Limit todos with id > in.After.
func (s *Service) List(ctx context.Context, in ListInput) (Page, error) {
	params := db.ListTodosParams{AfterID: in.After, PageSize: in.Limit + 1}
	switch in.Filter {
	case FilterAll:
	case FilterOpen:
		params.Done = new(false)
	case FilterDone:
		params.Done = new(true)
	}
	rows, err := s.q.ListTodos(ctx, params)
	if err != nil {
		return Page{}, fmt.Errorf("list todos after %d: %w", in.After, err)
	}
	page := Page{Items: rows}
	if len(rows) > int(in.Limit) {
		page.Items = rows[:in.Limit]
		next := page.Items[len(page.Items)-1].ID
		page.NextCursor = &next
	}
	return page, nil
}

// Update applies the non-nil fields of in.
func (s *Service) Update(ctx context.Context, id int64, in UpdateInput) (db.Todo, error) {
	params := db.UpdateTodoParams{ID: id, Done: in.Done}
	if in.Title != nil {
		title, err := normalizeTitle(*in.Title)
		if err != nil {
			return db.Todo{}, fmt.Errorf("update todo %d: %w", id, err)
		}
		params.Title = &title
	}
	t, err := s.q.UpdateTodo(ctx, params)
	if postgres.IsNotFound(err) {
		return db.Todo{}, fmt.Errorf("update todo %d: %w", id, ErrNotFound)
	}
	if err != nil {
		return db.Todo{}, fmt.Errorf("update todo %d: %w", id, err)
	}
	s.cache.Invalidate(ctx, todoKey(id))
	return t, nil
}

// Delete removes a todo.
func (s *Service) Delete(ctx context.Context, id int64) error {
	n, err := s.q.DeleteTodo(ctx, id)
	if err != nil {
		return fmt.Errorf("delete todo %d: %w", id, err)
	}
	if n == 0 {
		return fmt.Errorf("delete todo %d: %w", id, ErrNotFound)
	}
	s.cache.Invalidate(ctx, todoKey(id))
	return nil
}

func normalizeTitle(t string) (string, error) {
	t = strings.TrimSpace(t)
	if t == "" {
		return "", ErrBlankTitle
	}
	return t, nil
}
