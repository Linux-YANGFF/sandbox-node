package storage

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/privcalc/sandbox-node/internal/infrastructure/grpc/types"
	"github.com/privcalc/sandbox-node/pkg/config"
)

// MinIOStorage MinIO存储实现
type MinIOStorage struct {
	client       *minio.Client
	config       *config.StorageConfig
	endpoint     string
	bucketLookup minio.BucketLookupType
}

// NewMinIOStorage 创建MinIO存储实例
func NewMinIOStorage(cfg *config.StorageConfig) (*MinIOStorage, error) {
	// 兼容旧配置构造：仍然使用静态凭证占位
	accessKey := "minioadmin" // TODO: 从配置读取
	secretKey := "minioadmin" // TODO: 从配置读取

	opts := RegisterOptions{
		ID:        "default",
		Type:      types.StorageTypeMinio,
		Endpoint:  cfg.MinioEndpoint,
		Region:    cfg.MinioRegion,
		UseSSL:    cfg.MinioUseSSL,
		PathStyle: true,
		Bucket:    "",
		Timeout:   30 * time.Second,
		AccessKey: accessKey,
		SecretKey: secretKey,
	}
	return NewMinIOWithOptions(opts)
}

// NewMinIOWithOptions 从注册参数构造实例
func NewMinIOWithOptions(opts RegisterOptions) (*MinIOStorage, error) {
	if opts.Endpoint == "" {
		return nil, fmt.Errorf("minio endpoint is required")
	}

	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   opts.Timeout,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: opts.TLSSkipVerify, // 测试环境可用
		},
	}

	cred := credentials.NewStaticV4(opts.AccessKey, opts.SecretKey, opts.SessionToken)

	bucketLookup := minio.BucketLookupAuto
	if opts.PathStyle {
		bucketLookup = minio.BucketLookupPath
	}

	client, err := minio.New(opts.Endpoint, &minio.Options{
		Creds:        cred,
		Secure:       opts.UseSSL,
		Region:       opts.Region,
		Transport:    transport,
		BucketLookup: bucketLookup,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create minio client: %w", err)
	}

	return &MinIOStorage{
		client:       client,
		config:       nil,
		endpoint:     opts.Endpoint,
		bucketLookup: bucketLookup,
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
		region := ""
		if s.config != nil {
			region = s.config.MinioRegion
		}
		if err := s.client.MakeBucket(ctx, bucket, minio.MakeBucketOptions{Region: region}); err != nil {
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

// HealthCheck 实时健康检查
func (s *MinIOStorage) HealthCheck(ctx context.Context) error {
	if s.config != nil && s.config.MinioRegion == "" {
		// region 为空不影响健康检查
		_ = s.config
	}
	// 如果存在默认 bucket，可用 ListBuckets 替代
	_, err := s.client.ListBuckets(ctx)
	return err
}
