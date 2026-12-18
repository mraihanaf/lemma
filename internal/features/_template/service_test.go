package __name___test

import (
	"errors"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/raipod/lemma/internal/db"
	"github.com/raipod/lemma/internal/features/__name__"
	rediscache "github.com/raipod/lemma/internal/platform/redis"
	"github.com/raipod/lemma/internal/testutil"
)

var env *testutil.Env

func TestMain(m *testing.M) { os.Exit(testutil.Main(m, &env)) }

func newService(t *testing.T) *__name__.Service {
	t.Helper()
	cache, err := rediscache.NewCache[db.__Entity__](env.Redis, rediscache.CacheConfig{Prefix: env.Prefix(t), TTL: time.Minute, Log: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	return __name__.NewService(db.New(env.NewPool(t)), cache)
}

func TestLifecycle(t *testing.T) {
	t.Parallel()
	svc := newService(t)
	it, err := svc.Create(t.Context(), "first")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := svc.Get(t.Context(), it.ID); err != nil || got.Name != "first" {
		t.Fatalf("get = %+v, %v", got, err)
	}
	if err := svc.Delete(t.Context(), it.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Get(t.Context(), it.ID); !errors.Is(err, __name__.ErrNotFound) {
		t.Errorf("get after delete err = %v, want ErrNotFound", err)
	}
}

func TestHTTP(t *testing.T) {
	t.Parallel()
	_, api := humatest.New(t)
	if err := __name__.Register(api, newService(t), slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		do   func() int
		want int
	}{
		{"create", func() int { return api.Post("/__name__", map[string]any{"name": "x"}).Code }, http.StatusCreated},
		{"create empty name", func() int { return api.Post("/__name__", map[string]any{"name": ""}).Code }, http.StatusUnprocessableEntity},
		{"get missing", func() int { return api.Get("/__name__/" + strconv.Itoa(9999)).Code }, http.StatusNotFound},
		{"delete missing", func() int { return api.Delete("/__name__/9999").Code }, http.StatusNotFound},
	}
	for _, tt := range tests {
		if got := tt.do(); got != tt.want {
			t.Errorf("%s = %d, want %d", tt.name, got, tt.want)
		}
	}
}
