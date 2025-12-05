package app

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/privcalc/sandbox-node/internal/domain/artifact"
	"github.com/privcalc/sandbox-node/internal/domain/sandbox"
	"github.com/privcalc/sandbox-node/internal/infrastructure/db"
	"github.com/privcalc/sandbox-node/internal/infrastructure/grpc"
	memrepo "github.com/privcalc/sandbox-node/internal/infrastructure/repository"
	sqlrepo "github.com/privcalc/sandbox-node/internal/infrastructure/repository/sqlite"
	"github.com/privcalc/sandbox-node/internal/service"
	"github.com/privcalc/sandbox-node/pkg/logger"
)

// initServices 初始化服务层
func (b *Builder) initServices(ctx context.Context, app *Application) error {
	// 1. 初始化仓库（选择SQLite或内存实现）
	var sandboxRepo sandbox.Repository
	var artifactRepo artifact.Repository

	if b.cfg.Database.Enabled && b.cfg.Database.Driver == "sqlite" && b.cfg.Database.DSN != "" {
		var sqlDB *sql.DB
		var err error
		sqlDB, err = db.OpenSQLite(b.cfg.Database.DSN)
		if err != nil {
			return fmt.Errorf("failed to open sqlite: %w", err)
		}
		if err := db.Migrate(ctx, sqlDB); err != nil {
			return fmt.Errorf("failed to migrate sqlite: %w", err)
		}
		sandboxRepo = sqlrepo.NewSandboxRepository(sqlDB)
		artifactRepo = sqlrepo.NewArtifactRepository(sqlDB)
	} else {
		sandboxRepo = memrepo.NewMemorySandboxRepository()
		artifactRepo = memrepo.NewMemoryArtifactRepository()
	}

	// 2. 初始化 gRPC 客户端
	grpcClient, err := grpc.NewClient(b.cfg)
	if err != nil {
		return fmt.Errorf("failed to create grpc client: %w", err)
	}

	// 3. 初始化核心服务
	sandboxSvc := service.NewSandboxService(
		b.cfg,
		b.runtime,
		b.eventBus,
		sandboxRepo,
	)

	artifactSvc := service.NewArtifactService(
		b.cfg,
		b.storage,
		b.runtime,
		sandboxSvc,
		artifactRepo,
	)
	// 临时解决 artifactRepo 注入问题，实际 artifactService 需要使用 repo

	dataSvc := service.NewDataService(
		b.cfg,
		b.storage,
	)

	// 4. 注入 Application
	app.SetSandboxService(sandboxSvc)
	app.SetRegistryService(grpcClient)
	app.SetArtifactService(artifactSvc)
	app.SetDataService(dataSvc)

	// 5. 注册模块（gRPC 注册客户端具备模块生命周期）
	app.RegisterModule(grpcClient)

	logger.Info("Services initialized")
	return nil
}
