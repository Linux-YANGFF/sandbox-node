// Package service 服务层实现
package service

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/google/uuid"
	"github.com/privcalc/sandbox-node/internal/domain/artifact"
	"github.com/privcalc/sandbox-node/internal/domain/sandbox"
	"github.com/privcalc/sandbox-node/internal/runtime"
	"github.com/privcalc/sandbox-node/internal/storage"
	"github.com/privcalc/sandbox-node/pkg/config"
	perr "github.com/privcalc/sandbox-node/pkg/errors"
	"github.com/privcalc/sandbox-node/pkg/logger"
	"go.uber.org/zap"
)

// artifactService 工件服务实现
type artifactService struct {
	config         *config.Config
	storage        storage.Storage
	runtime        runtime.Runtime
	sandboxService SandboxService
	repo           artifact.Repository

	// 内存缓存
	cache sync.Map
}

// NewArtifactService 创建工件服务
func NewArtifactService(
	cfg *config.Config,
	store storage.Storage,
	rt runtime.Runtime,
	sandboxSvc SandboxService,
	repo artifact.Repository,
) ArtifactService {
	return &artifactService{
		config:         cfg,
		storage:        store,
		runtime:        rt,
		sandboxService: sandboxSvc,
		repo:           repo,
	}
}

// Commit 从调试沙箱提交工件
func (s *artifactService) Commit(ctx context.Context, req *CommitArtifactRequest) (*artifact.Artifact, error) {
	logger.Info("Committing artifact",
		zap.String("sandbox_id", req.SandboxID),
		zap.String("message", req.CommitMessage),
	)

	// 1. 获取沙箱信息
	sb, err := s.sandboxService.Get(ctx, sandbox.ID(req.SandboxID))
	if err != nil {
		return nil, perr.Wrap(err, perr.CodeSandboxNotFound, "sandbox not found")
	}

	// 2. 验证沙箱类型和状态
	if sb.Type != sandbox.TypeDebug {
		return nil, perr.InvalidArgument("can only commit from debug sandbox")
	}
	if !sb.Status.IsRunning() {
		return nil, perr.New(perr.CodeSandboxNotRunning, "sandbox is not running")
	}

	// 3. 创建工件领域对象
	artifactID := artifact.ID(uuid.New().String()[:8])
	art, err := artifact.NewArtifact(artifactID, sb.WorkspaceID, req.SandboxID)
	if err != nil {
		return nil, err
	}
	art.SetCommitInfo(req.CommitMessage, req.EntryCommand)
	art.MarkUploading()

	// 4. 从 Pod 打包代码
	tarData, err := s.packageFromPod(ctx, sb)
	if err != nil {
		art.MarkFailed()
		return nil, perr.Wrap(err, perr.CodeInternal, "failed to package code")
	}

	// 5. 计算校验和
	checksum := s.calculateChecksum(tarData)

	// 6. 上传到 MinIO
	minioKey := art.GetMinioKey()
	reader := bytes.NewReader(tarData)
	if err := s.storage.Upload(ctx, s.config.Storage.ArtifactBucket, minioKey, reader, int64(len(tarData))); err != nil {
		art.MarkFailed()
		return nil, perr.Wrap(err, perr.CodeArtifactUploadFailed, "failed to upload artifact")
	}

	// 7. 更新工件信息
	art.SetStorageInfo(minioKey, int64(len(tarData)), checksum)
	art.MarkReady()

	// 8. 存储到缓存和仓库
	s.cache.Store(string(art.ID), art)
	if s.repo != nil {
		if err := s.repo.Create(ctx, art); err != nil {
			logger.Warn("Failed to save artifact to repo", zap.Error(err))
		}
	}

	logger.Info("Artifact committed successfully",
		zap.String("artifact_id", string(art.ID)),
		zap.Int64("size", art.Size),
		zap.String("checksum", art.Checksum),
	)

	return art, nil
}

// Get 获取工件
func (s *artifactService) Get(ctx context.Context, id artifact.ID) (*artifact.Artifact, error) {
	if val, ok := s.cache.Load(string(id)); ok {
		return val.(*artifact.Artifact), nil
	}

	if s.repo != nil {
		return s.repo.Get(ctx, id)
	}

	return nil, perr.NotFoundf("artifact not found: %s", id)
}

// Download 下载工件
func (s *artifactService) Download(ctx context.Context, id artifact.ID) (io.ReadCloser, error) {
	art, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}

	if !art.IsReady() {
		return nil, perr.InvalidArgument("artifact is not ready")
	}

	return s.storage.Download(ctx, s.config.Storage.ArtifactBucket, art.MinioPath)
}

// Extract 解压工件到指定目录
func (s *artifactService) Extract(ctx context.Context, id artifact.ID, targetDir string) error {
	logger.Info("Extracting artifact",
		zap.String("artifact_id", string(id)),
		zap.String("target_dir", targetDir),
	)

	// 1. 下载工件
	reader, err := s.Download(ctx, id)
	if err != nil {
		return perr.Wrap(err, perr.CodeArtifactDownloadFailed, "failed to download artifact")
	}
	defer reader.Close()

	// 2. 确保目标目录存在
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return perr.Wrap(err, perr.CodeInternal, "failed to create target dir")
	}

	// 3. 解压 tar.gz
	if err := s.extractTarGz(reader, targetDir); err != nil {
		return perr.Wrap(err, perr.CodeInternal, "failed to extract")
	}

	logger.Info("Artifact extracted successfully",
		zap.String("artifact_id", string(id)),
		zap.String("target_dir", targetDir),
	)

	return nil
}

// List 列出工作区的工件
func (s *artifactService) List(ctx context.Context, workspaceID string) ([]*artifact.Artifact, error) {
	// 优先从仓库获取
	if s.repo != nil {
		return s.repo.List(ctx, workspaceID)
	}

	// 降级到缓存
	var result []*artifact.Artifact

	s.cache.Range(func(key, value interface{}) bool {
		art := value.(*artifact.Artifact)
		if art.WorkspaceID == workspaceID {
			result = append(result, art)
		}
		return true
	})

	return result, nil
}

// Delete 删除工件
func (s *artifactService) Delete(ctx context.Context, id artifact.ID) error {
	art, err := s.Get(ctx, id)
	if err != nil {
		return perr.Wrap(err, perr.CodeArtifactNotFound, "artifact get failed")
	}

	// 1. 从存储删除
	if art.MinioPath != "" {
		if err := s.storage.Delete(ctx, s.config.Storage.ArtifactBucket, art.MinioPath); err != nil {
			logger.Warn("Failed to delete from storage", zap.Error(err))
		}
	}

	// 2. 从缓存删除
	s.cache.Delete(string(id))

	// 3. 从仓库删除
	if s.repo != nil {
		if err := s.repo.Delete(ctx, id); err != nil {
			logger.Warn("Failed to delete from repo", zap.Error(err))
		}
	}

	// 4. 标记为删除
	art.MarkDeleted()

	return nil
}

// packageFromPod 从 Pod 打包代码目录
func (s *artifactService) packageFromPod(ctx context.Context, sb *sandbox.Sandbox) ([]byte, error) {
	// 在 Pod 中执行 tar 命令
	// 使用 K8s exec API 执行: tar -czf - -C /work/code .

	// 这里简化实现，假设 runtime 支持 exec
	// 实际实现需要扩展 runtime 接口

	// 临时方案：假设代码已同步到主机目录
	localCodeDir := filepath.Join(s.config.Runtime.SandboxRoot, string(sb.ID), "code")

	// 检查目录是否存在
	if _, err := os.Stat(localCodeDir); os.IsNotExist(err) {
		// 如果本地目录不存在，尝试创建一个示例
		logger.Warn("Local code dir not found, creating empty archive")
		return s.createEmptyTarGz()
	}

	return s.createTarGz(localCodeDir)
}

// createTarGz 创建 tar.gz 归档
func (s *artifactService) createTarGz(sourceDir string) ([]byte, error) {
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)

	err := filepath.Walk(sourceDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// 计算相对路径
		relPath, err := filepath.Rel(sourceDir, path)
		if err != nil {
			return err
		}

		// 跳过根目录
		if relPath == "." {
			return nil
		}

		// 创建 tar header
		header, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		header.Name = relPath

		if err := tw.WriteHeader(header); err != nil {
			return err
		}

		// 写入文件内容
		if !info.IsDir() {
			file, err := os.Open(path)
			if err != nil {
				return err
			}
			defer file.Close()

			if _, err := io.Copy(tw, file); err != nil {
				return err
			}
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gw.Close(); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

// createEmptyTarGz 创建空的 tar.gz
func (s *artifactService) createEmptyTarGz() ([]byte, error) {
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)

	// 添加一个空的 run.sh
	header := &tar.Header{
		Name: "run.sh",
		Mode: 0755,
		Size: int64(len("#!/bin/bash\necho 'Hello from sandbox'\n")),
	}
	if err := tw.WriteHeader(header); err != nil {
		return nil, err
	}
	if _, err := tw.Write([]byte("#!/bin/bash\necho 'Hello from sandbox'\n")); err != nil {
		return nil, err
	}

	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gw.Close(); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

// extractTarGz 解压 tar.gz 到目标目录
func (s *artifactService) extractTarGz(reader io.Reader, targetDir string) error {
	gr, err := gzip.NewReader(reader)
	if err != nil {
		return err
	}
	defer gr.Close()

	tr := tar.NewReader(gr)

	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}

		targetPath := filepath.Join(targetDir, header.Name)

		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(targetPath, 0755); err != nil {
				return err
			}
		case tar.TypeReg:
			// 确保父目录存在
			if err := os.MkdirAll(filepath.Dir(targetPath), 0755); err != nil {
				return err
			}

			file, err := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(header.Mode))
			if err != nil {
				return err
			}

			if _, err := io.Copy(file, tr); err != nil {
				file.Close()
				return err
			}
			file.Close()
		}
	}

	return nil
}

// calculateChecksum 计算 SHA256 校验和
func (s *artifactService) calculateChecksum(data []byte) string {
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}
