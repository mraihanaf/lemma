package httpx_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/raipod/lemma/internal/platform/httpx"
)

var (
	errMissing  = httpx.NewDomainError(httpx.KindNotFound, "thing not found")
	errConflict = httpx.NewDomainError(httpx.KindConflict, "thing exists")
)

type out struct{ Body struct{ OK bool } }

func op(id string, declared ...*httpx.DomainError) httpx.Op {
	return httpx.Op{ID: id, Method: http.MethodGet, Path: "/" + id, Summary: "s", Tag: "t", Status: http.StatusOK, Errors: declared}
}

func TestRegisterMapsErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		ret        error
		declared   []*httpx.DomainError
		wantStatus int
		wantLog    string
	}{
		{name: "ok", wantStatus: http.StatusOK},
		{name: "declared", ret: errMissing, declared: []*httpx.DomainError{errMissing}, wantStatus: http.StatusNotFound},
		{name: "declared wrapped", ret: errors.Join(errors.New("ctx"), errConflict), declared: []*httpx.DomainError{errConflict}, wantStatus: http.StatusConflict},
		{name: "undeclared", ret: errConflict, declared: []*httpx.DomainError{errMissing}, wantStatus: http.StatusInternalServerError, wantLog: "undeclared domain error"},
		{name: "unknown", ret: errors.New("db down"), wantStatus: http.StatusInternalServerError, wantLog: "unhandled error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			log := slog.New(slog.NewTextHandler(&buf, nil))
			_, api := humatest.New(t)
			err := httpx.Register(api, log, op("get-thing", tt.declared...), func(context.Context, *struct{}) (*out, error) {
				if tt.ret != nil {
					return nil, tt.ret
				}
				return &out{}, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			resp := api.Get("/get-thing")
			if resp.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", resp.Code, tt.wantStatus, resp.Body)
			}
			if !strings.Contains(buf.String(), tt.wantLog) {
				t.Errorf("log = %q, want it to contain %q", buf.String(), tt.wantLog)
			}
		})
	}
}

func TestRegisterDeclaresStatuses(t *testing.T) {
	t.Parallel()
	_, api := humatest.New(t)
	o := op("get-thing", errMissing, errConflict, errMissing)
	if err := httpx.Register(api, slog.New(slog.DiscardHandler), o, func(context.Context, *struct{}) (*out, error) { return &out{}, nil }); err != nil {
		t.Fatal(err)
	}
	responses := api.OpenAPI().Paths["/get-thing"].Get.Responses
	for _, code := range []string{"404", "409"} {
		if _, ok := responses[code]; !ok {
			t.Errorf("response %s not declared in OpenAPI", code)
		}
	}
}

func TestRegisterRejectsInvalidOp(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		op   httpx.Op
	}{
		{name: "camelCase id", op: op("getThing")},
		{name: "missing summary", op: func() httpx.Op { o := op("get-thing"); o.Summary = ""; return o }()},
		{name: "missing status", op: func() httpx.Op { o := op("get-thing"); o.Status = 0; return o }()},
		{name: "nil error", op: op("get-thing", nil)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, api := humatest.New(t)
			err := httpx.Register(api, slog.New(slog.DiscardHandler), tt.op, func(context.Context, *struct{}) (*out, error) { return &out{}, nil })
			if err == nil {
				t.Fatal("want error")
			}
		})
	}
}
