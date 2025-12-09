package storage

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/privcalc/sandbox-node/internal/infrastructure/grpc/types"
	perr "github.com/privcalc/sandbox-node/pkg/errors"
)

// RegisterOptions 描述注册存储所需参数
type RegisterOptions struct {
	ID            string
	Type          types.StorageType
	Endpoint      string
	Region        string
	UseSSL        bool
	PathStyle     bool
	Bucket        string
	Prefix        string
	Timeout       time.Duration
	Metadata      map[string]string
	AccessKey     string
	SecretKey     string
	SessionToken  string
	CredentialRef *types.SecretRef
	TLSSkipVerify bool
}

// Status 存储健康状态
type Status struct {
	Healthy       bool
	Message       string
	LastCheckedAt time.Time
}

// Entry 注册表中的存储实例
type Entry struct {
	Options RegisterOptions
	Store   Storage
	Status  Status
}

// Builder 构造器定义
type Builder func(ctx context.Context, opts RegisterOptions) (Storage, error)

// Manager 存储注册表
type Manager struct {
	mu        sync.RWMutex
	entries   map[string]*Entry
	builders  map[types.StorageType]Builder
	defaultID string
}

// NewManager 创建管理器
func NewManager() *Manager {
	return &Manager{
		entries:  make(map[string]*Entry),
		builders: make(map[types.StorageType]Builder),
	}
}

// SetDefault 设置默认存储 ID
func (m *Manager) SetDefault(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.defaultID = id
}

// RegisterBuilder 注册构造器
func (m *Manager) RegisterBuilder(t types.StorageType, b Builder) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.builders[t] = b
}

// Register 注册或更新存储
func (m *Manager) Register(ctx context.Context, opts RegisterOptions) (*Status, error) {
	if opts.ID == "" {
		return nil, perr.InvalidArgument("storage id is required")
	}

	m.mu.RLock()
	builder, ok := m.builders[opts.Type]
	m.mu.RUnlock()
	if !ok {
		return nil, perr.InvalidArgument(fmt.Sprintf("unsupported storage type: %s", opts.Type))
	}

	store, err := builder(ctx, opts)
	if err != nil {
		return nil, perr.Wrap(err, perr.CodeInternal, "build storage failed")
	}

	st := Status{Healthy: true, Message: "ok", LastCheckedAt: time.Now()}
	if hc, ok := store.(HealthChecker); ok {
		if err := hc.HealthCheck(ctx); err != nil {
			st.Healthy = false
			st.Message = err.Error()
		}
	}

	entry := &Entry{
		Options: opts,
		Store:   store,
		Status:  st,
	}

	m.mu.Lock()
	m.entries[opts.ID] = entry
	if m.defaultID == "" {
		m.defaultID = opts.ID
	}
	m.mu.Unlock()

	return &st, nil
}

// Unregister 删除存储
func (m *Manager) Unregister(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.entries, id)
	if m.defaultID == id {
		m.defaultID = ""
	}
}

// Get 获取指定存储
func (m *Manager) Get(id string) (Storage, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	e, ok := m.entries[id]
	if !ok {
		return nil, false
	}
	return e.Store, true
}

// Default 获取默认存储
func (m *Manager) Default() (Storage, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.defaultID == "" {
		return nil, false
	}
	e, ok := m.entries[m.defaultID]
	if !ok {
		return nil, false
	}
	return e.Store, true
}

// Status 查询存储状态
func (m *Manager) Status(id string) (*Status, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	e, ok := m.entries[id]
	if !ok {
		return nil, false
	}
	st := e.Status
	return &st, true
}

// EntryOptions 获取存储的注册参数
func (m *Manager) EntryOptions(id string) (*RegisterOptions, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	e, ok := m.entries[id]
	if !ok {
		return nil, false
	}
	opts := e.Options
	return &opts, true
}
