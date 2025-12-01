package storage

import (
	"context"
	"fmt"
	"io"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/privcalc/sandbox-node/pkg/config"
)

// MinIOStorage MinIO存储实现
type MinIOStorage struct {
	client *minio.Client
	config *config.StorageConfig
}

// NewMinIOStorage 创建MinIO存储实例
func NewMinIOStorage(cfg *config.StorageConfig) (*MinIOStorage, error) {
	// 初始化MinIO客户端
	// 注意：这里假设STS Token或AccessKey/SecretKey的获取方式。
	// 在实际生产环境中，可能需要更复杂的认证逻辑，例如通过STS服务获取临时凭证。
	// 这里为了简化，我们暂时假设配置中包含静态凭证，或者后续支持动态更新。
	// 根据设计文档，沙箱节点可能需要使用STS Token。
	// 为了通用性，我们先支持标准的静态凭证，STS逻辑可以在业务层处理或扩展此Client。

	// 这里的AccessKey和SecretKey可能来自配置，也可能为空（如果是STS模式，可能需要运行时注入）
	// 暂时假设从环境变量或配置文件读取
	accessKey := "minioadmin" // TODO: 从配置读取
	secretKey := "minioadmin" // TODO: 从配置读取

	client, err := minio.New(cfg.MinioEndpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: cfg.MinioUseSSL,
		Region: cfg.MinioRegion,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create minio client: %w", err)
	}

	return &MinIOStorage{
		client: client,
		config: cfg,
	}, nil
}

// Upload 上传文件
func (s *MinIOStorage) Upload(ctx context.Context, bucket, key string, reader io.Reader, size int64) error {
	// 检查Bucket是否存在，不存在则创建（仅针对开发环境，生产环境通常预先创建）
	exists, err := s.client.BucketExists(ctx, bucket)
	if err != nil {
		return fmt.Errorf("failed to check bucket existence: %w", err)
	}
	if !exists {
		// 尝试创建Bucket
		if err := s.client.MakeBucket(ctx, bucket, minio.MakeBucketOptions{Region: s.config.MinioRegion}); err != nil {
			return fmt.Errorf("failed to create bucket: %w", err)
		}
	}

	_, err = s.client.PutObject(ctx, bucket, key, reader, size, minio.PutObjectOptions{
		ContentType: "application/octet-stream",
	})
	if err != nil {
		return fmt.Errorf("failed to upload object: %w", err)
	}

	return nil
}

// Download 下载文件
func (s *MinIOStorage) Download(ctx context.Context, bucket, key string) (io.ReadCloser, error) {
	obj, err := s.client.GetObject(ctx, bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to get object: %w", err)
	}
	return obj, nil
}

// Delete 删除文件
func (s *MinIOStorage) Delete(ctx context.Context, bucket, key string) error {
	return s.client.RemoveObject(ctx, bucket, key, minio.RemoveObjectOptions{})
}

// Stat 获取文件信息
func (s *MinIOStorage) Stat(ctx context.Context, bucket, key string) (*Object, error) {
	info, err := s.client.StatObject(ctx, bucket, key, minio.StatObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to stat object: %w", err)
	}

	return &Object{
		Key:          info.Key,
		Size:         info.Size,
		ContentType:  info.ContentType,
		LastModified: info.LastModified.Unix(),
	}, nil
}
