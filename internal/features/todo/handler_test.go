package todo_test

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/raipod/lemma/internal/features/todo"
)

func newAPI(t *testing.T) humatest.TestAPI {
	t.Helper()
	_, api := humatest.New(t)
	if err := todo.Register(api, newFixture(t).svc, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	return api
}

type problem struct {
	Status int    `json:"status"`
	Detail string `json:"detail"`
	Errors []struct {
		Location string `json:"location"`
	} `json:"errors"`
}

func TestCreateTodoHTTP(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		body       map[string]any
		wantStatus int
		wantLoc    string
		wantDetail string
	}{
		{name: "created", body: map[string]any{"title": "ship it"}, wantStatus: http.StatusCreated},
		{name: "empty title", body: map[string]any{"title": ""}, wantStatus: http.StatusUnprocessableEntity, wantLoc: "body.title"},
		{name: "too long", body: map[string]any{"title": strings.Repeat("x", 201)}, wantStatus: http.StatusUnprocessableEntity, wantLoc: "body.title"},
		{name: "blank title", body: map[string]any{"title": "   "}, wantStatus: http.StatusUnprocessableEntity, wantDetail: "title must not be blank"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			resp := newAPI(t).Post("/todo", tt.body)
			if resp.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", resp.Code, tt.wantStatus, resp.Body)
			}
			if tt.wantStatus < 400 {
				return
			}
			if ct := resp.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
				t.Errorf("content-type = %q", ct)
			}
			var p problem
			if err := json.Unmarshal(resp.Body.Bytes(), &p); err != nil {
				t.Fatal(err)
			}
			if tt.wantLoc != "" && (len(p.Errors) == 0 || p.Errors[0].Location != tt.wantLoc) {
				t.Errorf("problem = %+v, want location %q", p, tt.wantLoc)
			}
			if tt.wantDetail != "" && p.Detail != tt.wantDetail {
				t.Errorf("detail = %q, want %q", p.Detail, tt.wantDetail)
			}
		})
	}
}

func TestTodoLifecycleHTTP(t *testing.T) {
	t.Parallel()
	api := newAPI(t)

	resp := api.Post("/todo", map[string]any{"title": "write tests"})
	if resp.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", resp.Code, resp.Body)
	}
	var created todo.Todo
	if err := json.Unmarshal(resp.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	var raw struct {
		CreatedAt string `json:"createdAt"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &raw); err != nil || !strings.HasSuffix(raw.CreatedAt, "Z") {
		t.Errorf("createdAt = %q (%v), want UTC with Z suffix", raw.CreatedAt, err)
	}

	path := "/todo/" + strconv.FormatInt(created.ID, 10)
	if got := api.Get(path); got.Code != http.StatusOK {
		t.Errorf("get = %d", got.Code)
	}
	if patch := api.Patch(path, map[string]any{"done": true}); patch.Code != http.StatusOK || !strings.Contains(patch.Body.String(), `"done":true`) {
		t.Errorf("patch = %d %s", patch.Code, patch.Body)
	}
	if list := api.Get("/todo?status=done"); list.Code != http.StatusOK || !strings.Contains(list.Body.String(), "write tests") {
		t.Errorf("list done = %d %s", list.Code, list.Body)
	}
	if list := api.Get("/todo?status=open"); list.Code != http.StatusOK || strings.Contains(list.Body.String(), "write tests") {
		t.Errorf("list open = %d %s", list.Code, list.Body)
	}
	if bad := api.Get("/todo?status=later"); bad.Code != http.StatusUnprocessableEntity {
		t.Errorf("list bad status = %d, want 422", bad.Code)
	}
	if del := api.Delete(path); del.Code != http.StatusNoContent {
		t.Errorf("delete = %d", del.Code)
	}
	if gone := api.Get(path); gone.Code != http.StatusNotFound {
		t.Errorf("get after delete = %d, want 404", gone.Code)
	}
}

func TestNotFoundHTTP(t *testing.T) {
	t.Parallel()
	api := newAPI(t)
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/todo/12345"},
		{http.MethodDelete, "/todo/12345"},
	} {
		if resp := api.Do(tc.method, tc.path); resp.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", tc.method, tc.path, resp.Code)
		}
	}
	if resp := api.Patch("/todo/12345", map[string]any{"done": true}); resp.Code != http.StatusNotFound {
		t.Errorf("patch = %d, want 404", resp.Code)
	}
	if resp := api.Get("/todo/0"); resp.Code != http.StatusUnprocessableEntity {
		t.Errorf("get id=0 = %d, want 422", resp.Code)
	}
}
