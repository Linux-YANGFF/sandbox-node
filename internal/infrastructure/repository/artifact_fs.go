package repository

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/privcalc/sandbox-node/internal/domain/artifact"
	"github.com/privcalc/sandbox-node/pkg/config"
	perr "github.com/privcalc/sandbox-node/pkg/errors"
)

// FileSystemArtifactRepo 基于文件系统的工件仓库
// 结构: {sandbox_root}/artifacts/{workspace_id}/{artifact_id}/
//   - meta.json: 元数据
//   - code.tar.gz: 代码包 (可选，如果解压了就不需要)
//   - content/: 解压后的内容
type fileSystemArtifactRepo struct {
	rootDir string
	mu      sync.RWMutex // 仅用于保护并发文件操作（如果需要）
}

// NewFileSystemArtifactRepo 创建文件系统工件仓库
func NewFileSystemArtifactRepo(cfg *config.Config) artifact.Repository {
	return &fileSystemArtifactRepo{
		rootDir: filepath.Join(cfg.Runtime.SandboxRoot, "artifacts"),
	}
}

// getArtifactDir 获取工件根目录
func (r *fileSystemArtifactRepo) getArtifactDir(workspaceID, artifactID string) string {
	return filepath.Join(r.rootDir, workspaceID, artifactID)
}

// getMetaPath 获取元数据文件路径
func (r *fileSystemArtifactRepo) getMetaPath(workspaceID, artifactID string) string {
	return filepath.Join(r.getArtifactDir(workspaceID, artifactID), "meta.json")
}

// Create 创建工件（仅保存元数据）
func (r *fileSystemArtifactRepo) Create(ctx context.Context, a *artifact.Artifact) error {
	dir := r.getArtifactDir(a.WorkspaceID, string(a.ID))
	if err := os.MkdirAll(dir, 0755); err != nil {
		return perr.Wrap(err, perr.CodeInternal, "failed to create artifact directory")
	}

	return r.saveMeta(a)
}

// saveMeta 保存元数据到 meta.json
func (r *fileSystemArtifactRepo) saveMeta(a *artifact.Artifact) error {
	metaPath := r.getMetaPath(a.WorkspaceID, string(a.ID))
	file, err := os.Create(metaPath)
	if err != nil {
		return perr.Wrap(err, perr.CodeInternal, "failed to create meta file")
	}
	defer file.Close()

	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(a); err != nil {
		return perr.Wrap(err, perr.CodeInternal, "failed to encode meta")
	}
	return nil
}

// Get 获取工件
func (r *fileSystemArtifactRepo) Get(ctx context.Context, id artifact.ID) (*artifact.Artifact, error) {
	// 由于 Get 接口只传入 ID，我们需要遍历工作区或要求上层传入 workspaceID。
	// 但为了保持接口兼容，我们可以先尝试搜索。
	// 优化方案：这里为了性能，假设 ID 唯一，遍历所有工作区目录查找。
	// 更好的方案是修改接口传入 workspaceID，但暂不修改 domain 接口。

	var foundPath string
	err := filepath.Walk(r.rootDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() && info.Name() == string(id) {
			foundPath = filepath.Join(path, "meta.json")
			return filepath.SkipDir // 找到后停止当前目录深入，但 Walk 无法直接停止所有，只能返回错误
		}
		return nil
	})

	// 如果 Walk 没有简便的停止方法，我们可以手动扫描第一层目录（workspace_id）
	entries, err := os.ReadDir(r.rootDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, perr.NotFound("artifact root dir not found")
		}
		return nil, perr.Wrap(err, perr.CodeInternal, "failed to list workspaces")
	}

	for _, entry := range entries {
		if entry.IsDir() {
			metaPath := r.getMetaPath(entry.Name(), string(id))
			if _, err := os.Stat(metaPath); err == nil {
				foundPath = metaPath
				break
			}
		}
	}

	if foundPath == "" {
		return nil, perr.NotFound("artifact not found")
	}

	return r.loadMeta(foundPath)
}

// loadMeta 从文件加载元数据
func (r *fileSystemArtifactRepo) loadMeta(path string) (*artifact.Artifact, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, perr.Wrap(err, perr.CodeInternal, "failed to open meta file")
	}
	defer file.Close()

	var a artifact.Artifact
	if err := json.NewDecoder(file).Decode(&a); err != nil {
		return nil, perr.Wrap(err, perr.CodeInternal, "failed to decode meta")
	}

	// 动态检查状态：如果 meta 说 Ready，但目录空的，修正为 Failed
	// 这里可以加入自愈逻辑
	return &a, nil
}

// Update 更新工件
func (r *fileSystemArtifactRepo) Update(ctx context.Context, a *artifact.Artifact) error {
	// 检查是否存在
	metaPath := r.getMetaPath(a.WorkspaceID, string(a.ID))
	if _, err := os.Stat(metaPath); os.IsNotExist(err) {
		return perr.NotFound("artifact not found")
	}
	return r.saveMeta(a)
}

// Delete 删除工件
func (r *fileSystemArtifactRepo) Delete(ctx context.Context, id artifact.ID) error {
	// 同样需要先找到
	a, err := r.Get(ctx, id)
	if err != nil {
		return err
	}

	dir := r.getArtifactDir(a.WorkspaceID, string(id))
	if err := os.RemoveAll(dir); err != nil {
		return perr.Wrap(err, perr.CodeInternal, "failed to delete artifact directory")
	}
	return nil
}

// List 列出工作区工件
func (r *fileSystemArtifactRepo) List(ctx context.Context, workspaceID string) ([]*artifact.Artifact, error) {
	wsDir := filepath.Join(r.rootDir, workspaceID)
	entries, err := os.ReadDir(wsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []*artifact.Artifact{}, nil
		}
		return nil, perr.Wrap(err, perr.CodeInternal, "failed to list artifacts")
	}

	var result []*artifact.Artifact
	for _, entry := range entries {
		if entry.IsDir() {
			metaPath := filepath.Join(wsDir, entry.Name(), "meta.json")
			if a, err := r.loadMeta(metaPath); err == nil {
				result = append(result, a)
			}
		}
	}
	return result, nil
}

// ListBySandbox 列出指定沙箱的工件（需要遍历）
func (r *fileSystemArtifactRepo) ListBySandbox(ctx context.Context, sandboxID string) ([]*artifact.Artifact, error) {
	// 这是一个低效操作，但在无索引文件系统中只能遍历
	// 假设我们只在单个 Workspace 内搜索？接口没传 WorkspaceID，所以必须全盘扫描或者限制范围。
	// 为了性能，建议上层业务逻辑传入 WorkspaceID。
	// 这里简化实现：遍历所有。

	var result []*artifact.Artifact

	// 遍历所有 Workspace
	wsEntries, err := os.ReadDir(r.rootDir)
	if err != nil {
		return nil, nil // 忽略错误
	}

	for _, wsEntry := range wsEntries {
		if !wsEntry.IsDir() {
			continue
		}
		list, _ := r.List(ctx, wsEntry.Name())
		for _, a := range list {
			if a.SandboxID == sandboxID {
				result = append(result, a)
			}
		}
	}

	return result, nil
}

// GetLatestBySandbox 获取最新工件
func (r *fileSystemArtifactRepo) GetLatestBySandbox(ctx context.Context, sandboxID string) (*artifact.Artifact, error) {
	list, err := r.ListBySandbox(ctx, sandboxID)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, perr.NotFound("artifact not found")
	}

	// 寻找最新的
	var latest *artifact.Artifact
	for _, a := range list {
		if latest == nil || a.CreatedAt.After(latest.CreatedAt) {
			latest = a
		}
	}
	return latest, nil
}

// Upload 实现 Storage 接口的部分逻辑，用于保存文件内容
// 注意：这部分逻辑其实可以合并到 Service 层，Repository 只管元数据。
// 但根据接口定义，这里也可以提供辅助方法。
func (r *fileSystemArtifactRepo) SaveContent(ctx context.Context, a *artifact.Artifact, reader io.Reader) error {
	dir := r.getArtifactDir(a.WorkspaceID, string(a.ID))
	contentDir := filepath.Join(dir, "content")
	if err := os.MkdirAll(contentDir, 0755); err != nil {
		return err
	}

	// 1. 保存 tar.gz (可选，便于备份)
	tarPath := filepath.Join(dir, "code.tar.gz")
	outFile, err := os.Create(tarPath)
	if err != nil {
		return err
	}
	defer outFile.Close()

	// 使用 TeeReader 同时写入文件和解压
	// 或者先写入文件，再重新读取解压
	if _, err := io.Copy(outFile, reader); err != nil {
		return err
	}

	// 2. 解压
	tarFile, err := os.Open(tarPath)
	if err != nil {
		return err
	}
	defer tarFile.Close()

	return extractTarGz(tarFile, contentDir)
}

func extractTarGz(gzipStream io.Reader, dest string) error {
	uncompressedStream, err := gzip.NewReader(gzipStream)
	if err != nil {
		return err
	}
	defer uncompressedStream.Close()

	tarReader := tar.NewReader(uncompressedStream)

	for {
		header, err := tarReader.Next()

		if err == io.EOF {
			break
		}

		if err != nil {
			return err
		}

		target := filepath.Join(dest, header.Name)

		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0755); err != nil {
				return err
			}
		case tar.TypeReg:
			outFile, err := os.Create(target)
			if err != nil {
				return err
			}
			if _, err := io.Copy(outFile, tarReader); err != nil {
				outFile.Close()
				return err
			}
			outFile.Close()
		}
	}
	return nil
}
