package postgres_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/raipod/lemma/internal/db"
	"github.com/raipod/lemma/internal/platform/postgres"
	"github.com/raipod/lemma/internal/testutil"
)

var env *testutil.Env

func TestMain(m *testing.M) { os.Exit(testutil.Main(m, &env)) }

func TestWithTx(t *testing.T) {
	t.Parallel()
	errBoom := errors.New("boom")
	tests := []struct {
		name      string
		fn        func(ctx context.Context, q *db.Queries) error
		wantErr   error
		wantCount int
	}{
		{name: "commits", fn: func(ctx context.Context, q *db.Queries) error {
			_, err := q.CreateTodo(ctx, "a")
			return err
		}, wantCount: 1},
		{name: "rolls back on error", fn: func(ctx context.Context, q *db.Queries) error {
			if _, err := q.CreateTodo(ctx, "b"); err != nil {
				return err
			}
			return errBoom
		}, wantErr: errBoom, wantCount: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			pool := env.NewPool(t)
			if err := postgres.WithTx(t.Context(), pool, func(q *db.Queries) error { return tt.fn(t.Context(), q) }); !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			rows, err := db.New(pool).ListTodos(t.Context(), db.ListTodosParams{PageSize: 10})
			if err != nil || len(rows) != tt.wantCount {
				t.Errorf("rows = %d (%v), want %d", len(rows), err, tt.wantCount)
			}
		})
	}
}
