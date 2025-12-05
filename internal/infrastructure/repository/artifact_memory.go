package repository

import (
	"context"
	"fmt"
	"sync"

	"github.com/privcalc/sandbox-node/internal/domain/artifact"
	perr "github.com/privcalc/sandbox-node/pkg/errors"
)

type memoryArtifactRepo struct {
	data sync.Map
}

func NewMemoryArtifactRepository() artifact.Repository {
	return &memoryArtifactRepo{}
}

func (r *memoryArtifactRepo) Create(ctx context.Context, a *artifact.Artifact) error {
	r.data.Store(string(a.ID), a)
	return nil
}

func (r *memoryArtifactRepo) Get(ctx context.Context, id artifact.ID) (*artifact.Artifact, error) {
	val, ok := r.data.Load(string(id))
	if !ok {
		return nil, perr.NotFound("artifact not found")
	}
	return val.(*artifact.Artifact), nil
}

func (r *memoryArtifactRepo) Update(ctx context.Context, a *artifact.Artifact) error {
	r.data.Store(string(a.ID), a)
	return nil
}

func (r *memoryArtifactRepo) Delete(ctx context.Context, id artifact.ID) error {
	r.data.Delete(string(id))
	return nil
}

func (r *memoryArtifactRepo) List(ctx context.Context, workspaceID string) ([]*artifact.Artifact, error) {
	var result []*artifact.Artifact
	r.data.Range(func(key, value interface{}) bool {
		a := value.(*artifact.Artifact)
		if a.WorkspaceID == workspaceID {
			result = append(result, a)
		}
		return true
	})
	return result, nil
}

func (r *memoryArtifactRepo) ListBySandbox(ctx context.Context, sandboxID string) ([]*artifact.Artifact, error) {
	var result []*artifact.Artifact
	r.data.Range(func(key, value interface{}) bool {
		a := value.(*artifact.Artifact)
		if a.SandboxID == sandboxID {
			result = append(result, a)
		}
		return true
	})
	return result, nil
}

func (r *memoryArtifactRepo) GetLatestBySandbox(ctx context.Context, sandboxID string) (*artifact.Artifact, error) {
	list, err := r.ListBySandbox(ctx, sandboxID)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, fmt.Errorf("artifact not found")
	}
	// 简单返回最后一个，实际应该按创建时间排序
	return list[len(list)-1], nil
}
