package storage

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/privcalc/sandbox-node/internal/infrastructure/grpc/types"
)

// minimal test to ensure manager wiring compiles
func TestManagerRegisterAndStatus(t *testing.T) {
	mgr := NewManager()
	// 使用 mock 构造器，避免外部依赖
	mgr.RegisterBuilder(types.StorageTypeMinio, func(ctx context.Context, opts RegisterOptions) (Storage, error) {
		return &noopStorage{}, nil
	})

	_, err := mgr.Register(context.Background(), RegisterOptions{
		ID:        "test",
		Type:      types.StorageTypeMinio,
		Endpoint:  "localhost:9000",
		UseSSL:    false,
		PathStyle: true,
		Timeout:   1 * time.Second,
		AccessKey: "ak",
		SecretKey: "sk",
	})
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}

	if st, ok := mgr.Status("test"); !ok || st == nil {
		t.Fatalf("status not found")
	}
}

type noopStorage struct{}

func (n *noopStorage) Upload(ctx context.Context, bucket, key string, reader io.Reader, size int64) error {
	return nil
}
func (n *noopStorage) Download(ctx context.Context, bucket, key string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader("")), nil
}
func (n *noopStorage) Delete(ctx context.Context, bucket, key string) error {
	return nil
}
func (n *noopStorage) Stat(ctx context.Context, bucket, key string) (*Object, error) {
	return &Object{}, nil
}
