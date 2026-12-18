package testutil

import (
	"context"
	"fmt"

	"github.com/testcontainers/testcontainers-go"
	tcminio "github.com/testcontainers/testcontainers-go/modules/minio"

	"github.com/raipod/lemma/internal/platform/storage"
)

// StartMinIO launches MinIO and returns a storage.Config for it plus a stop function.
// The bucket must be created by the caller.
func StartMinIO(ctx context.Context) (storage.Config, func(context.Context) error, error) {
	c, err := tcminio.Run(ctx, "cgr.dev/chainguard/minio:latest")
	if err != nil {
		return storage.Config{}, nil, fmt.Errorf("start minio: %w", err)
	}
	stop := func(ctx context.Context) error {
		return testcontainers.TerminateContainer(c, testcontainers.StopContext(ctx))
	}
	host, err := c.ConnectionString(ctx)
	if err != nil {
		return storage.Config{}, nil, fmt.Errorf("minio endpoint: %w", err)
	}
	return storage.Config{
		Endpoint:  "http://" + host,
		Region:    "us-east-1",
		Bucket:    "test",
		AccessKey: c.Username,
		SecretKey: c.Password,
	}, stop, nil
}
