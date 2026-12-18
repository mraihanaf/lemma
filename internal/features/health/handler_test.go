package health_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/raipod/lemma/internal/features/health"
)

func ok(context.Context) error   { return nil }
func down(context.Context) error { return errors.New("connection refused") }

func TestHealthHTTP(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		checks     []health.Check
		wantStatus int
		wantBody   string
		wantLog    string
	}{
		{
			name:       "all up",
			checks:     []health.Check{{Name: "postgres", Ping: ok}, {Name: "redis", Ping: ok}},
			wantStatus: http.StatusOK,
			wantBody:   `{"checks":{"postgres":"ok","redis":"ok"},"status":"ok"}`,
		},
		{
			name:       "no checks",
			wantStatus: http.StatusOK,
			wantBody:   `{"checks":{},"status":"ok"}`,
		},
		{
			name:       "redis down",
			checks:     []health.Check{{Name: "postgres", Ping: ok}, {Name: "redis", Ping: down}},
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   "a dependency is unavailable",
			wantLog:    "check=redis",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var logs bytes.Buffer
			log := slog.New(slog.NewTextHandler(&logs, nil))
			_, api := humatest.New(t)
			if err := health.Register(api, health.NewService(log, tt.checks...), log); err != nil {
				t.Fatal(err)
			}
			resp := api.Get("/health")
			if resp.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", resp.Code, tt.wantStatus, resp.Body)
			}
			body := resp.Body.String()
			if tt.wantStatus == http.StatusOK {
				var got, want any
				if err := json.Unmarshal([]byte(body), &got); err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal([]byte(tt.wantBody), &want); err != nil {
					t.Fatal(err)
				}
				gb, _ := json.Marshal(got)
				wb, _ := json.Marshal(want)
				if !bytes.Equal(gb, wb) {
					t.Errorf("body = %s, want %s", gb, wb)
				}
			} else {
				if ct := resp.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
					t.Errorf("content-type = %q", ct)
				}
				if !strings.Contains(body, tt.wantBody) || strings.Contains(body, "connection refused") {
					t.Errorf("body = %s, want %q without internal error text", body, tt.wantBody)
				}
			}
			if !strings.Contains(logs.String(), tt.wantLog) {
				t.Errorf("logs = %q, want %q", logs.String(), tt.wantLog)
			}
		})
	}
}
