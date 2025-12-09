package storage

import (
	"context"
	"io"
)

// Object 存储对象元数据
type Object struct {
	Key          string
	Size         int64
	ContentType  string
	LastModified int64
}

// Storage 存储接口抽象
type Storage interface {
	// Upload 上传文件
	Upload(ctx context.Context, bucket, key string, reader io.Reader, size int64) error

	// Download 下载文件
	Download(ctx context.Context, bucket, key string) (io.ReadCloser, error)

	// Delete 删除文件
	Delete(ctx context.Context, bucket, key string) error

	// Stat 获取文件信息
	Stat(ctx context.Context, bucket, key string) (*Object, error)
}

// HealthChecker 可选的健康检查接口
type HealthChecker interface {
	HealthCheck(ctx context.Context) error
}
