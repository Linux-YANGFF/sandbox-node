package repository

import (
	"context"
	"sync"

	"github.com/privcalc/sandbox-node/internal/domain/sandbox"
	perr "github.com/privcalc/sandbox-node/pkg/errors"
)

type memorySandboxRepo struct {
	data sync.Map
}

func NewMemorySandboxRepository() sandbox.Repository {
	return &memorySandboxRepo{}
}

func (r *memorySandboxRepo) Create(ctx context.Context, s *sandbox.Sandbox) error {
	r.data.Store(string(s.ID), s)
	return nil
}

func (r *memorySandboxRepo) Get(ctx context.Context, id sandbox.ID) (*sandbox.Sandbox, error) {
	val, ok := r.data.Load(string(id))
	if !ok {
		return nil, perr.NotFound("sandbox not found")
	}
	return val.(*sandbox.Sandbox), nil
}

func (r *memorySandboxRepo) Update(ctx context.Context, s *sandbox.Sandbox) error {
	r.data.Store(string(s.ID), s)
	return nil
}

func (r *memorySandboxRepo) Delete(ctx context.Context, id sandbox.ID) error {
	r.data.Delete(string(id))
	return nil
}

func (r *memorySandboxRepo) List(ctx context.Context, workspaceID string) ([]*sandbox.Sandbox, error) {
	var result []*sandbox.Sandbox
	r.data.Range(func(key, value interface{}) bool {
		s := value.(*sandbox.Sandbox)
		if s.WorkspaceID == workspaceID {
			result = append(result, s)
		}
		return true
	})
	return result, nil
}

func (r *memorySandboxRepo) ListByStatus(ctx context.Context, status sandbox.Status) ([]*sandbox.Sandbox, error) {
	var result []*sandbox.Sandbox
	r.data.Range(func(key, value interface{}) bool {
		s := value.(*sandbox.Sandbox)
		if s.Status == status {
			result = append(result, s)
		}
		return true
	})
	return result, nil
}

func (r *memorySandboxRepo) ListActive(ctx context.Context) ([]*sandbox.Sandbox, error) {
	var result []*sandbox.Sandbox
	r.data.Range(func(key, value interface{}) bool {
		s := value.(*sandbox.Sandbox)
		if !s.Status.IsTerminal() {
			result = append(result, s)
		}
		return true
	})
	return result, nil
}
