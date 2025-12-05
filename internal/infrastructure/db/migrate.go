package db

import (
	"context"
	"database/sql"
)

// Migrate 创建基础表结构
func Migrate(ctx context.Context, db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS artifacts (
            id TEXT PRIMARY KEY,
            workspace_id TEXT NOT NULL,
            sandbox_id TEXT NOT NULL,
            status TEXT NOT NULL,
            minio_path TEXT,
            size INTEGER,
            checksum TEXT,
            commit_message TEXT,
            entry_command TEXT,
            version INTEGER,
            created_at DATETIME,
            updated_at DATETIME
        );`,
		`CREATE INDEX IF NOT EXISTS idx_artifacts_workspace ON artifacts(workspace_id);`,
		`CREATE INDEX IF NOT EXISTS idx_artifacts_sandbox ON artifacts(sandbox_id);`,
		`CREATE TABLE IF NOT EXISTS sandboxes (
            id TEXT PRIMARY KEY,
            workspace_id TEXT NOT NULL,
            type TEXT NOT NULL,
            status TEXT NOT NULL,
            artifact_id TEXT,
            resources_cpu TEXT,
            resources_memory TEXT,
            resources_storage TEXT,
            runtime_class TEXT,
            pod_name TEXT,
            pod_namespace TEXT,
            node_name TEXT,
            pod_ip TEXT,
            created_at DATETIME,
            updated_at DATETIME,
            started_at DATETIME,
            completed_at DATETIME,
            exit_code INTEGER,
            error TEXT
        );`,
		`CREATE INDEX IF NOT EXISTS idx_sandboxes_workspace ON sandboxes(workspace_id);`,
		`CREATE INDEX IF NOT EXISTS idx_sandboxes_status ON sandboxes(status);`,
		`CREATE TABLE IF NOT EXISTS tasks (
            id TEXT PRIMARY KEY,
            sandbox_id TEXT NOT NULL,
            status TEXT NOT NULL,
            data_path TEXT,
            data_encrypted_aes_key TEXT,
            data_checksum TEXT,
            result_path TEXT,
            result_encrypted_sender_key TEXT,
            exit_code INTEGER,
            error TEXT,
            created_at DATETIME,
            updated_at DATETIME,
            started_at DATETIME,
            completed_at DATETIME
        );`,
		`CREATE INDEX IF NOT EXISTS idx_tasks_sandbox ON tasks(sandbox_id);`,
		`CREATE INDEX IF NOT EXISTS idx_tasks_status ON tasks(status);`,
	}
	for _, s := range stmts {
		if _, err := db.ExecContext(ctx, s); err != nil {
			return err
		}
	}
	return nil
}
