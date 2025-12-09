package grpc

import (
	"context"
	"time"

	"github.com/privcalc/sandbox-node/internal/infrastructure/grpc/types"
	"github.com/privcalc/sandbox-node/internal/storage"
	perr "github.com/privcalc/sandbox-node/pkg/errors"
	"github.com/privcalc/sandbox-node/pkg/logger"
	"go.uber.org/zap"
)

// StorageService gRPC 服务端实现（占位）
type StorageService struct {
	mgr *storage.Manager
}

// NewStorageService 创建服务
func NewStorageService(mgr *storage.Manager) *StorageService {
	return &StorageService{mgr: mgr}
}

// RegisterStorage 注册或更新存储
func (s *StorageService) RegisterStorage(ctx context.Context, req *types.RegisterStorageRequest) (*types.RegisterStorageResponse, error) {
	if s.mgr == nil {
		return nil, perr.Unavailable("storage manager not ready")
	}
	if req == nil {
		return nil, perr.InvalidArgument("request is nil")
	}

	timeout := time.Duration(req.TimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	opts := storage.RegisterOptions{
		ID:            req.StorageId,
		Type:          req.StorageType,
		Endpoint:      req.Endpoint,
		Region:        req.Region,
		UseSSL:        req.UseSSL,
		PathStyle:     req.PathStyle,
		Bucket:        req.Bucket,
		Prefix:        req.Prefix,
		Timeout:       timeout,
		Metadata:      req.Metadata,
		AccessKey:     req.AccessKey,
		SecretKey:     req.SecretKey,
		SessionToken:  req.SessionToken,
		CredentialRef: req.CredentialRef,
		TLSSkipVerify: req.TLSSkipVerify,
	}

	status, err := s.mgr.Register(ctx, opts)
	if err != nil {
		logger.Warn("Register storage failed",
			zap.String("storage_id", req.StorageId),
			zap.String("type", string(req.StorageType)),
			zap.Error(err),
		)
		return nil, err
	}

	return &types.RegisterStorageResponse{
		Status:   "OK",
		Healthy:  status.Healthy,
		Message:  status.Message,
		Endpoint: req.Endpoint,
	}, nil
}

// GetStorageStatus 查询存储状态
func (s *StorageService) GetStorageStatus(ctx context.Context, req *types.GetStorageStatusRequest) (*types.GetStorageStatusResponse, error) {
	if s.mgr == nil {
		return nil, perr.Unavailable("storage manager not ready")
	}
	if req == nil || req.StorageId == "" {
		return nil, perr.InvalidArgument("storage id is required")
	}

	status, ok := s.mgr.Status(req.StorageId)
	if !ok {
		return nil, perr.NotFound("storage not found")
	}

	entryOpts, _ := s.mgr.EntryOptions(req.StorageId)

	resp := &types.GetStorageStatusResponse{
		StorageId: req.StorageId,
		StorageType: func() types.StorageType {
			if entryOpts != nil {
				return entryOpts.Type
			}
			return ""
		}(),
		Healthy:       status.Healthy,
		Message:       status.Message,
		LastCheckedAt: status.LastCheckedAt.Unix(),
	}

	return resp, nil
}
