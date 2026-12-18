package redis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// Key is a cache key. Build it with NewKey inside a feature's keys.go.
type Key struct{ s string }

// NewKey joins parts with ":".
func NewKey(parts ...string) Key {
	return Key{s: strings.Join(parts, ":")}
}

func (k Key) String() string { return k.s }

// CacheConfig configures a Cache.
type CacheConfig struct {
	Prefix string
	TTL    time.Duration
	Log    *slog.Logger
}

// Cache is a read-through JSON cache in front of a source of truth. Redis failures never
// reach the caller: they are logged and the loader is used instead.
type Cache[T any] struct {
	client *Client
	prefix string
	ttl    time.Duration
	log    *slog.Logger
	fill   *redis.Script
}

// fillScript sets KEYS[1] only if the generation KEYS[2] still equals ARGV[1], so a fill
// that raced with Invalidate cannot store a stale value.
const fillScript = `
local gen = redis.call('GET', KEYS[2]) or '0'
if gen ~= ARGV[1] then return 0 end
redis.call('SET', KEYS[1], ARGV[2], 'PX', ARGV[3])
return 1
`

// NewCache builds a Cache. TTL must be positive.
func NewCache[T any](client *Client, cfg CacheConfig) (*Cache[T], error) {
	if cfg.TTL <= 0 {
		return nil, fmt.Errorf("new cache %q: TTL must be positive, got %s", cfg.Prefix, cfg.TTL)
	}
	if cfg.Log == nil {
		return nil, fmt.Errorf("new cache %q: Log is required", cfg.Prefix)
	}
	return &Cache[T]{client: client, prefix: cfg.Prefix, ttl: cfg.TTL, log: cfg.Log, fill: redis.NewScript(fillScript)}, nil
}

// GetOrLoad returns the cached value for key, or calls load and caches its result.
// Errors from load are returned unchanged; Redis errors are only logged.
func (c *Cache[T]) GetOrLoad(ctx context.Context, key Key, load func(context.Context) (T, error)) (T, error) {
	var zero T
	if key.s == "" {
		return zero, errors.New("cache get: empty key (build keys with NewKey in keys.go)")
	}
	valKey, genKey := c.keys(key)

	raw, err := c.client.rdb.Get(ctx, valKey).Bytes()
	switch {
	case err == nil:
		var v T
		if err := json.Unmarshal(raw, &v); err == nil {
			return v, nil
		}
		c.log.WarnContext(ctx, "cache decode failed; reloading", slog.String("key", key.s), slog.Any("error", err))
	case !errors.Is(err, redis.Nil):
		c.log.WarnContext(ctx, "cache get failed; using source of truth", slog.String("key", key.s), slog.Any("error", err))
		return load(ctx)
	}

	gen, err := c.client.rdb.Get(ctx, genKey).Result()
	switch {
	case errors.Is(err, redis.Nil):
		gen = "0"
	case err != nil:
		c.log.WarnContext(ctx, "cache generation read failed; skipping fill", slog.String("key", key.s), slog.Any("error", err))
		return load(ctx)
	}

	v, err := load(ctx)
	if err != nil {
		return zero, err
	}
	payload, err := json.Marshal(v)
	if err != nil {
		c.log.WarnContext(ctx, "cache encode failed", slog.String("key", key.s), slog.Any("error", err))
		return v, nil
	}
	ms := strconv.FormatInt(c.ttl.Milliseconds(), 10)
	if err := c.fill.Run(ctx, c.client.rdb, []string{valKey, genKey}, gen, payload, ms).Err(); err != nil {
		c.log.WarnContext(ctx, "cache fill failed", slog.String("key", key.s), slog.Any("error", err))
	}
	return v, nil
}

// Invalidate drops key and blocks any in-flight fill that read the old value.
// Call it after every write to the source of truth.
func (c *Cache[T]) Invalidate(ctx context.Context, key Key) {
	valKey, genKey := c.keys(key)
	_, err := c.client.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.Incr(ctx, genKey)
		p.PExpire(ctx, genKey, 2*c.ttl)
		p.Del(ctx, valKey)
		return nil
	})
	if err != nil {
		c.log.WarnContext(ctx, "cache invalidate failed", slog.String("key", key.s), slog.Any("error", err))
	}
}

func (c *Cache[T]) keys(key Key) (val, gen string) {
	return c.prefix + key.s, c.prefix + key.s + ":gen"
}
