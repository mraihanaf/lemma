package app

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/raipod/lemma/internal/testutil"
)

var tenv *testutil.Env

func TestMain(m *testing.M) { os.Exit(testutil.Main(m, &tenv)) }

func TestServerEndToEnd(t *testing.T) {
	t.Parallel()
	log := slog.New(slog.DiscardHandler)
	cfg := Config{RequestTimeout: 5 * time.Second, CacheTTL: time.Minute}
	deps, err := newDeps(cfg, log, tenv.NewPool(t), tenv.Redis)
	if err != nil {
		t.Fatal(err)
	}
	h, err := newHandler(cfg, deps)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	steps := []struct {
		method, path, body string
		want               int
		contains           string
	}{
		{http.MethodGet, "/healthz", "", http.StatusNoContent, ""},
		{http.MethodGet, "/health", "", http.StatusOK, `"checks":{"postgres":"ok","redis":"ok"}`},
		{http.MethodPost, "/todo", `{"title":"e2e"}`, http.StatusCreated, `"id":1`},
		{http.MethodPost, "/todo", `{"title":"   "}`, http.StatusUnprocessableEntity, "title must not be blank"},
		{http.MethodGet, "/todo/1", "", http.StatusOK, `"done":false`},
		{http.MethodPatch, "/todo/1", `{"done":true}`, http.StatusOK, `"done":true`},
		{http.MethodGet, "/todo/1", "", http.StatusOK, `"done":true`},
		{http.MethodGet, "/todo?status=done", "", http.StatusOK, `"title":"e2e"`},
		{http.MethodDelete, "/todo/1", "", http.StatusNoContent, ""},
		{http.MethodGet, "/todo/1", "", http.StatusNotFound, "todo not found"},
	}
	for _, s := range steps {
		req, err := http.NewRequestWithContext(t.Context(), s.method, srv.URL+s.path, strings.NewReader(s.body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != s.want || !strings.Contains(string(body), s.contains) {
			t.Fatalf("%s %s = %d %s; want %d containing %q", s.method, s.path, resp.StatusCode, body, s.want, s.contains)
		}
	}
}
