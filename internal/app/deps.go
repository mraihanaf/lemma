package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/raipod/lemma/internal/db"
	"github.com/raipod/lemma/internal/features/health"
	"github.com/raipod/lemma/internal/features/todo"
	"github.com/raipod/lemma/internal/platform/postgres"
	rediscache "github.com/raipod/lemma/internal/platform/redis"
)

const cachePrefix = "lemma:"

// Deps is every long-lived dependency, constructed by hand in NewDeps.
type Deps struct {
	Log      *slog.Logger
	Pool     *pgxpool.Pool
	Redis    *rediscache.Client
	Services services
}

type services struct {
	todo   *todo.Service
	health *health.Service
}

// NewDeps connects to infrastructure and builds services.
func NewDeps(ctx context.Context, cfg Config, log *slog.Logger) (*Deps, error) {
	pool, err := postgres.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("init postgres: %w", err)
	}
	rdb, err := rediscache.NewClient(cfg.RedisURL)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("init redis: %w", err)
	}
	d, err := newDeps(cfg, log, pool, rdb)
	if err != nil {
		pool.Close()
		return nil, errors.Join(err, rdb.Close())
	}
	return d, nil
}

func newDeps(cfg Config, log *slog.Logger, pool *pgxpool.Pool, rdb *rediscache.Client) (*Deps, error) {
	todoCache, err := rediscache.NewCache[db.Todo](rdb, rediscache.CacheConfig{Prefix: cachePrefix, TTL: cfg.CacheTTL, Log: log})
	if err != nil {
		return nil, fmt.Errorf("init todo cache: %w", err)
	}
	return &Deps{
		Log:   log,
		Pool:  pool,
		Redis: rdb,
		Services: services{
			todo: todo.NewService(db.New(pool), todoCache),
			health: health.NewService(log,
				health.Check{Name: "postgres", Ping: pool.Ping},
				health.Check{Name: "redis", Ping: rdb.Ping},
			),
		},
	}, nil
}

// Close releases connections.
func (d *Deps) Close(ctx context.Context) {
	d.Pool.Close()
	if err := d.Redis.Close(); err != nil {
		d.Log.WarnContext(ctx, "close redis", slog.Any("error", err))
	}
}
