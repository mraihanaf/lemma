package redis_test

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"testing"
	"time"

	rediscache "github.com/raipod/lemma/internal/platform/redis"
	"github.com/raipod/lemma/internal/testutil"
)

var env *testutil.Env

func TestMain(m *testing.M) { os.Exit(testutil.Main(m, &env)) }

type item struct{ N int }

func newCache(t *testing.T, client *rediscache.Client) *rediscache.Cache[item] {
	t.Helper()
	c, err := rediscache.NewCache[item](client, rediscache.CacheConfig{Prefix: env.Prefix(t), TTL: time.Minute, Log: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

type source struct {
	n     int
	calls int
}

func (s *source) load(context.Context) (item, error) {
	s.calls++
	return item{N: s.n}, nil
}

func TestNewCacheRejectsBadConfig(t *testing.T) {
	t.Parallel()
	log := slog.New(slog.DiscardHandler)
	for _, cfg := range []rediscache.CacheConfig{
		{Prefix: "p:", TTL: 0, Log: log},
		{Prefix: "p:", TTL: -time.Second, Log: log},
		{Prefix: "p:", TTL: time.Second},
	} {
		if _, err := rediscache.NewCache[item](env.Redis, cfg); err == nil {
			t.Errorf("NewCache(%+v) = nil error, want error", cfg)
		}
	}
}

func TestGetOrLoad(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	c := newCache(t, env.Redis)
	key := rediscache.NewKey("item", "1")
	src := &source{n: 1}

	for range 2 {
		got, err := c.GetOrLoad(ctx, key, src.load)
		if err != nil || got.N != 1 {
			t.Fatalf("GetOrLoad = %+v, %v", got, err)
		}
	}
	if src.calls != 1 {
		t.Errorf("load calls = %d, want 1 (second read must hit the cache)", src.calls)
	}

	src.n = 2
	c.Invalidate(ctx, key)
	if got, _ := c.GetOrLoad(ctx, key, src.load); got.N != 2 {
		t.Errorf("after invalidate = %d, want 2", got.N)
	}
}

func TestGetOrLoadPropagatesLoadError(t *testing.T) {
	t.Parallel()
	errBoom := errors.New("boom")
	c := newCache(t, env.Redis)
	_, err := c.GetOrLoad(t.Context(), rediscache.NewKey("x"), func(context.Context) (item, error) { return item{}, errBoom })
	if !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want boom", err)
	}
	if _, err := c.GetOrLoad(t.Context(), rediscache.Key{}, func(context.Context) (item, error) { return item{}, nil }); err == nil {
		t.Error("empty key must fail")
	}
}

func TestStaleFillIsRejected(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	c := newCache(t, env.Redis)
	key := rediscache.NewKey("item", "race")
	src := &source{n: 1}

	got, err := c.GetOrLoad(ctx, key, func(ctx context.Context) (item, error) {
		v, err := src.load(ctx)
		src.n = 2
		c.Invalidate(ctx, key)
		return v, err
	})
	if err != nil || got.N != 1 {
		t.Fatalf("racing read = %+v, %v", got, err)
	}
	if got, _ := c.GetOrLoad(ctx, key, src.load); got.N != 2 {
		t.Errorf("cache holds stale value %d after a racing write, want 2", got.N)
	}
}

func TestRedisDownFallsBack(t *testing.T) {
	t.Parallel()
	dead, err := rediscache.NewClient("redis://127.0.0.1:1/0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = dead.Close() })
	c := newCache(t, dead)
	src := &source{n: 7}
	got, err := c.GetOrLoad(t.Context(), rediscache.NewKey("item", "1"), src.load)
	if err != nil || got.N != 7 {
		t.Fatalf("GetOrLoad = %+v, %v; want fallback to loader", got, err)
	}
	c.Invalidate(t.Context(), rediscache.NewKey("item", "1"))
}
