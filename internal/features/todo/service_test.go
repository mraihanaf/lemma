package todo_test

import (
	"errors"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/raipod/lemma/internal/db"
	"github.com/raipod/lemma/internal/features/todo"
	rediscache "github.com/raipod/lemma/internal/platform/redis"
	"github.com/raipod/lemma/internal/testutil"
)

var env *testutil.Env

func TestMain(m *testing.M) { os.Exit(testutil.Main(m, &env)) }

type fixture struct {
	svc *todo.Service
	q   *db.Queries
}

func newCache(t *testing.T, client *rediscache.Client) *rediscache.Cache[db.Todo] {
	t.Helper()
	c, err := rediscache.NewCache[db.Todo](client, rediscache.CacheConfig{Prefix: env.Prefix(t), TTL: time.Minute, Log: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	q := db.New(env.NewPool(t))
	return fixture{svc: todo.NewService(q, newCache(t, env.Redis)), q: q}
}

func TestCreate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		title     string
		wantTitle string
		wantErr   error
	}{
		{name: "creates open todo", title: "buy milk", wantTitle: "buy milk"},
		{name: "trims title", title: "  walk dog  ", wantTitle: "walk dog"},
		{name: "blank title", title: "   ", wantErr: todo.ErrBlankTitle},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := newFixture(t).svc.Create(t.Context(), tt.title)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr == nil && (got.Title != tt.wantTitle || got.Done) {
				t.Errorf("got %+v, want open todo %q", got, tt.wantTitle)
			}
		})
	}
}

func TestGet(t *testing.T) {
	t.Parallel()

	t.Run("not found", func(t *testing.T) {
		t.Parallel()
		if _, err := newFixture(t).svc.Get(t.Context(), 999); !errors.Is(err, todo.ErrNotFound) {
			t.Fatalf("err = %v, want ErrNotFound", err)
		}
	})

	t.Run("second read is served from cache", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		td := testutil.CreateTodo(t, f.q, "cached")
		if _, err := f.svc.Get(t.Context(), td.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := f.q.DeleteTodo(t.Context(), td.ID); err != nil {
			t.Fatal(err)
		}
		if got, err := f.svc.Get(t.Context(), td.ID); err != nil || got.ID != td.ID {
			t.Fatalf("expected cache hit, got %+v, %v", got, err)
		}
	})

	t.Run("redis down falls back to postgres", func(t *testing.T) {
		t.Parallel()
		q := db.New(env.NewPool(t))
		dead, err := rediscache.NewClient("redis://127.0.0.1:1/0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = dead.Close() })
		td := testutil.CreateTodo(t, q, "fallback")
		got, err := todo.NewService(q, newCache(t, dead)).Get(t.Context(), td.ID)
		if err != nil || got.Title != "fallback" {
			t.Fatalf("expected postgres fallback, got %+v, %v", got, err)
		}
	})
}

func TestUpdate(t *testing.T) {
	t.Parallel()
	newTitle, blank, done := "renamed", " ", true
	tests := []struct {
		name    string
		unknown bool
		in      todo.UpdateInput
		check   func(db.Todo) bool
		wantErr error
	}{
		{name: "renames", in: todo.UpdateInput{Title: &newTitle}, check: func(t db.Todo) bool { return t.Title == newTitle && !t.Done }},
		{name: "marks done", in: todo.UpdateInput{Done: &done}, check: func(t db.Todo) bool { return t.Done && t.Title == "original" }},
		{name: "blank title", in: todo.UpdateInput{Title: &blank}, wantErr: todo.ErrBlankTitle},
		{name: "unknown id", unknown: true, in: todo.UpdateInput{Done: &done}, wantErr: todo.ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			td := testutil.CreateTodo(t, f.q, "original")
			if _, err := f.svc.Get(t.Context(), td.ID); err != nil {
				t.Fatal(err)
			}
			id := td.ID
			if tt.unknown {
				id = 9999
			}
			if _, err := f.svc.Update(t.Context(), id, tt.in); !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}
			fresh, err := f.svc.Get(t.Context(), td.ID)
			if err != nil || !tt.check(fresh) {
				t.Errorf("after update (cache must be invalidated): %+v, %v", fresh, err)
			}
		})
	}
}

func TestDelete(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	td := testutil.CreateTodo(t, f.q, "gone")
	if _, err := f.svc.Get(t.Context(), td.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Delete(t.Context(), td.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Get(t.Context(), td.ID); !errors.Is(err, todo.ErrNotFound) {
		t.Errorf("after delete err = %v, want ErrNotFound", err)
	}
	if err := f.svc.Delete(t.Context(), td.ID); !errors.Is(err, todo.ErrNotFound) {
		t.Errorf("second delete err = %v, want ErrNotFound", err)
	}
}

func TestList(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	done := true
	for i, title := range []string{"a", "b", "c"} {
		td := testutil.CreateTodo(t, f.q, title)
		if i == 1 {
			if _, err := f.svc.Update(t.Context(), td.ID, todo.UpdateInput{Done: &done}); err != nil {
				t.Fatal(err)
			}
		}
	}
	p1, err := f.svc.List(t.Context(), todo.ListInput{Limit: 2, Filter: todo.FilterAll})
	if err != nil || len(p1.Items) != 2 || p1.NextCursor == nil {
		t.Fatalf("page1 = %+v, %v", p1, err)
	}
	p2, err := f.svc.List(t.Context(), todo.ListInput{After: *p1.NextCursor, Limit: 2, Filter: todo.FilterAll})
	if err != nil || len(p2.Items) != 1 || p2.NextCursor != nil {
		t.Fatalf("page2 = %+v, %v", p2, err)
	}
	for _, tc := range []struct {
		filter todo.Filter
		want   int
	}{{todo.FilterOpen, 2}, {todo.FilterDone, 1}} {
		p, err := f.svc.List(t.Context(), todo.ListInput{Limit: 10, Filter: tc.filter})
		if err != nil || len(p.Items) != tc.want {
			t.Errorf("filter %d = %d items (%v), want %d", tc.filter, len(p.Items), err, tc.want)
		}
	}
}
