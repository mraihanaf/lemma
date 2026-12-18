// Package testutil starts real Postgres, Redis and MinIO containers for tests.
package testutil

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"

	schema "github.com/raipod/lemma/db"
	"github.com/raipod/lemma/internal/db"
	rediscache "github.com/raipod/lemma/internal/platform/redis"
)

const templateDB = "template_app"

// Env holds the running containers.
type Env struct {
	Redis *rediscache.Client

	pgURL     *url.URL
	admin     *pgxpool.Pool
	seq       atomic.Int64
	terminate []testcontainers.Container
}

// Main starts the containers, runs the package's tests and stops the containers.
// Use it as: func TestMain(m *testing.M) { os.Exit(testutil.Main(m, &env)) }.
func Main(m *testing.M, env **Env) int {
	ctx := context.Background()
	e, err := Start(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "start test containers", slog.Any("error", err))
		return 1
	}
	*env = e
	defer func() {
		if err := e.Stop(ctx); err != nil {
			slog.ErrorContext(ctx, "stop test containers", slog.Any("error", err))
		}
	}()
	return m.Run()
}

// Start launches Postgres (schema applied to a template database) and Redis.
func Start(ctx context.Context) (*Env, error) {
	e := &Env{}

	pg, err := tcpostgres.Run(ctx, "postgres:17-alpine",
		tcpostgres.WithDatabase("postgres"),
		tcpostgres.WithUsername("test"),
		tcpostgres.WithPassword("test"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		return nil, fmt.Errorf("start postgres: %w", err)
	}
	e.terminate = append(e.terminate, pg)

	dsn, err := pg.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return nil, errors.Join(fmt.Errorf("postgres dsn: %w", err), e.Stop(ctx))
	}
	if e.pgURL, err = url.Parse(dsn); err != nil {
		return nil, errors.Join(fmt.Errorf("parse postgres dsn: %w", err), e.Stop(ctx))
	}
	if e.admin, err = pgxpool.New(ctx, dsn); err != nil {
		return nil, errors.Join(fmt.Errorf("admin pool: %w", err), e.Stop(ctx))
	}
	if err := e.buildTemplate(ctx); err != nil {
		return nil, errors.Join(err, e.Stop(ctx))
	}

	rd, err := tcredis.Run(ctx, "redis:7-alpine")
	if err != nil {
		return nil, errors.Join(fmt.Errorf("start redis: %w", err), e.Stop(ctx))
	}
	e.terminate = append(e.terminate, rd)
	redisURL, err := rd.ConnectionString(ctx)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("redis url: %w", err), e.Stop(ctx))
	}
	if e.Redis, err = rediscache.NewClient(redisURL); err != nil {
		return nil, errors.Join(err, e.Stop(ctx))
	}
	return e, nil
}

func (e *Env) buildTemplate(ctx context.Context) error {
	if _, err := e.admin.Exec(ctx, "CREATE DATABASE "+templateDB); err != nil {
		return fmt.Errorf("create template db: %w", err)
	}
	conn, err := pgx.Connect(ctx, e.dsnFor(templateDB))
	if err != nil {
		return fmt.Errorf("connect template db: %w", err)
	}
	_, execErr := conn.Exec(ctx, schema.SQL)
	closeErr := conn.Close(ctx)
	if err := errors.Join(execErr, closeErr); err != nil {
		return fmt.Errorf("apply schema: %w", err)
	}
	return nil
}

// Stop terminates all containers.
func (e *Env) Stop(ctx context.Context) error {
	if e.admin != nil {
		e.admin.Close()
	}
	var errs []error
	for _, c := range e.terminate {
		errs = append(errs, testcontainers.TerminateContainer(c, testcontainers.StopContext(ctx)))
	}
	if e.Redis != nil {
		errs = append(errs, e.Redis.Close())
	}
	return errors.Join(errs...)
}

// NewPool returns a pool on a fresh database cloned from the schema template.
func (e *Env) NewPool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	ctx := context.WithoutCancel(t.Context())
	name := fmt.Sprintf("t_%d_%d", time.Now().UnixNano(), e.seq.Add(1))
	if _, err := e.admin.Exec(ctx, fmt.Sprintf("CREATE DATABASE %s TEMPLATE %s", name, templateDB)); err != nil {
		t.Fatalf("clone database: %v", err)
	}
	pool, err := pgxpool.New(ctx, e.dsnFor(name))
	if err != nil {
		t.Fatalf("connect cloned database: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		if _, err := e.admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Logf("drop database %s: %v", name, err)
		}
	})
	return pool
}

// Prefix returns a Redis key prefix unique to the test.
func (e *Env) Prefix(t testing.TB) string {
	t.Helper()
	return fmt.Sprintf("%s:%d:", strings.ReplaceAll(t.Name(), "/", "_"), e.seq.Add(1))
}

func (e *Env) dsnFor(database string) string {
	u := *e.pgURL
	u.Path = "/" + database
	return u.String()
}

// CreateTodo inserts an open todo and fails the test on error.
func CreateTodo(t testing.TB, q db.Querier, title string) db.Todo {
	t.Helper()
	td, err := q.CreateTodo(t.Context(), title)
	if err != nil {
		t.Fatalf("create fixture todo: %v", err)
	}
	return td
}
