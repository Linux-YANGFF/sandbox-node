package storage

import (
	"context"

	"github.com/privcalc/sandbox-node/internal/infrastructure/grpc/types"
)

// RegisterDefaultBuilders 注册内置存储构造器
func RegisterDefaultBuilders(mgr *Manager) {
	if mgr == nil {
		return
	}
	mgr.RegisterBuilder(types.StorageTypeMinio, func(ctx context.Context, opts RegisterOptions) (Storage, error) {
		return NewMinIOWithOptions(opts)
	})
}
