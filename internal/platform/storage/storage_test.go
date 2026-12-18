package storage_test

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/raipod/lemma/internal/platform/storage"
	"github.com/raipod/lemma/internal/testutil"
)

func TestPutGetPresign(t *testing.T) {
	ctx := t.Context()
	cfg, stop, err := testutil.StartMinIO(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stop(ctx) })

	c, err := storage.New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.EnsureBucket(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.Put(ctx, "hello.txt", strings.NewReader("hi"), "text/plain"); err != nil {
		t.Fatal(err)
	}
	r, err := c.Get(ctx, "hello.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	if b, _ := io.ReadAll(r); string(b) != "hi" {
		t.Errorf("body = %q", b)
	}
	u, err := c.PresignGet(ctx, "hello.txt", time.Minute)
	if err != nil || !strings.Contains(u, "X-Amz-Signature") {
		t.Errorf("presign = %q, %v", u, err)
	}
}
