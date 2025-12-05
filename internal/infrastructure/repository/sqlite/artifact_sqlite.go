package sqlite

import (
	"context"
	"database/sql"

	"github.com/privcalc/sandbox-node/internal/domain/artifact"
	perr "github.com/privcalc/sandbox-node/pkg/errors"
)

type artifactRepo struct {
	db *sql.DB
}

func NewArtifactRepository(db *sql.DB) artifact.Repository {
	return &artifactRepo{db: db}
}

func (r *artifactRepo) Create(ctx context.Context, a *artifact.Artifact) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO artifacts(
        id, workspace_id, sandbox_id, status, minio_path, size, checksum,
        commit_message, entry_command, version, created_at, updated_at
    ) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		a.ID, a.WorkspaceID, a.SandboxID, a.Status, a.MinioPath, a.Size, a.Checksum,
		a.CommitMessage, a.EntryCommand, a.Version, a.CreatedAt, a.UpdatedAt,
	)
	if err != nil {
		return perr.Wrap(err, perr.CodeInternal, "artifact create failed")
	}
	return nil
}

func (r *artifactRepo) Get(ctx context.Context, id artifact.ID) (*artifact.Artifact, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, workspace_id, sandbox_id, status, minio_path, size, checksum,
        commit_message, entry_command, version, created_at, updated_at FROM artifacts WHERE id=?`, id)
	var a artifact.Artifact
	err := row.Scan(
		&a.ID, &a.WorkspaceID, &a.SandboxID, &a.Status, &a.MinioPath, &a.Size, &a.Checksum,
		&a.CommitMessage, &a.EntryCommand, &a.Version, &a.CreatedAt, &a.UpdatedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, perr.NotFound("artifact not found")
		}
		return nil, perr.Wrap(err, perr.CodeInternal, "artifact get failed")
	}
	return &a, nil
}

func (r *artifactRepo) Update(ctx context.Context, a *artifact.Artifact) error {
	_, err := r.db.ExecContext(ctx, `UPDATE artifacts SET 
        workspace_id=?, sandbox_id=?, status=?, minio_path=?, size=?, checksum=?,
        commit_message=?, entry_command=?, version=?, updated_at=? WHERE id=?`,
		a.WorkspaceID, a.SandboxID, a.Status, a.MinioPath, a.Size, a.Checksum,
		a.CommitMessage, a.EntryCommand, a.Version, a.UpdatedAt, a.ID,
	)
	if err != nil {
		return perr.Wrap(err, perr.CodeInternal, "artifact update failed")
	}
	return nil
}

func (r *artifactRepo) Delete(ctx context.Context, id artifact.ID) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM artifacts WHERE id=?`, id)
	if err != nil {
		return perr.Wrap(err, perr.CodeInternal, "artifact delete failed")
	}
	return nil
}

func (r *artifactRepo) List(ctx context.Context, workspaceID string) ([]*artifact.Artifact, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, workspace_id, sandbox_id, status, minio_path, size, checksum,
        commit_message, entry_command, version, created_at, updated_at FROM artifacts WHERE workspace_id=?`, workspaceID)
	if err != nil {
		return nil, perr.Wrap(err, perr.CodeInternal, "artifact list failed")
	}
	defer rows.Close()
	var list []*artifact.Artifact
	for rows.Next() {
		var a artifact.Artifact
		if err := rows.Scan(
			&a.ID, &a.WorkspaceID, &a.SandboxID, &a.Status, &a.MinioPath, &a.Size, &a.Checksum,
			&a.CommitMessage, &a.EntryCommand, &a.Version, &a.CreatedAt, &a.UpdatedAt,
		); err != nil {
			return nil, perr.Wrap(err, perr.CodeInternal, "artifact scan failed")
		}
		list = append(list, &a)
	}
	if rows.Err() != nil {
		return nil, perr.Wrap(rows.Err(), perr.CodeInternal, "artifact list rows error")
	}
	return list, nil
}

func (r *artifactRepo) ListBySandbox(ctx context.Context, sandboxID string) ([]*artifact.Artifact, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, workspace_id, sandbox_id, status, minio_path, size, checksum,
        commit_message, entry_command, version, created_at, updated_at FROM artifacts WHERE sandbox_id=? ORDER BY created_at ASC`, sandboxID)
	if err != nil {
		return nil, perr.Wrap(err, perr.CodeInternal, "artifact list by sandbox failed")
	}
	defer rows.Close()
	var list []*artifact.Artifact
	for rows.Next() {
		var a artifact.Artifact
		if err := rows.Scan(
			&a.ID, &a.WorkspaceID, &a.SandboxID, &a.Status, &a.MinioPath, &a.Size, &a.Checksum,
			&a.CommitMessage, &a.EntryCommand, &a.Version, &a.CreatedAt, &a.UpdatedAt,
		); err != nil {
			return nil, perr.Wrap(err, perr.CodeInternal, "artifact scan failed")
		}
		list = append(list, &a)
	}
	if rows.Err() != nil {
		return nil, perr.Wrap(rows.Err(), perr.CodeInternal, "artifact list rows error")
	}
	return list, nil
}

func (r *artifactRepo) GetLatestBySandbox(ctx context.Context, sandboxID string) (*artifact.Artifact, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, workspace_id, sandbox_id, status, minio_path, size, checksum,
        commit_message, entry_command, version, created_at, updated_at FROM artifacts WHERE sandbox_id=? ORDER BY created_at DESC LIMIT 1`, sandboxID)
	var a artifact.Artifact
	err := row.Scan(
		&a.ID, &a.WorkspaceID, &a.SandboxID, &a.Status, &a.MinioPath, &a.Size, &a.Checksum,
		&a.CommitMessage, &a.EntryCommand, &a.Version, &a.CreatedAt, &a.UpdatedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, perr.NotFound("artifact not found")
		}
		return nil, perr.Wrap(err, perr.CodeInternal, "artifact get latest failed")
	}
	return &a, nil
}
