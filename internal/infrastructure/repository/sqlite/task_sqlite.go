package sqlite

import (
	"context"
	"database/sql"

	"github.com/privcalc/sandbox-node/internal/domain/sandbox"
	"github.com/privcalc/sandbox-node/internal/domain/task"
	perr "github.com/privcalc/sandbox-node/pkg/errors"
)

type taskRepo struct {
	db *sql.DB
}

func NewTaskRepository(db *sql.DB) task.Repository {
	return &taskRepo{db: db}
}

func (r *taskRepo) Create(ctx context.Context, t *task.Task) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO tasks(
        id, sandbox_id, status, data_path, data_encrypted_aes_key, data_checksum,
        result_path, result_encrypted_sender_key, exit_code, error,
        created_at, updated_at, started_at, completed_at
    ) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		t.ID, t.SandboxID, t.Status, t.Data.DataPath, t.Data.EncryptedAESKey, t.Data.Checksum,
		t.Result.ResultPath, t.Result.EncryptedSenderKey, t.ExitCode, t.Error,
		t.CreatedAt, t.UpdatedAt, t.StartedAt, t.CompletedAt,
	)
	if err != nil {
		return perr.Wrap(err, perr.CodeInternal, "task create failed")
	}
	return nil
}

func (r *taskRepo) Get(ctx context.Context, id task.ID) (*task.Task, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, sandbox_id, status, data_path, data_encrypted_aes_key, data_checksum,
        result_path, result_encrypted_sender_key, exit_code, error,
        created_at, updated_at, started_at, completed_at FROM tasks WHERE id=?`, id)
	var t task.Task
	err := row.Scan(
		&t.ID, &t.SandboxID, &t.Status, &t.Data.DataPath, &t.Data.EncryptedAESKey, &t.Data.Checksum,
		&t.Result.ResultPath, &t.Result.EncryptedSenderKey, &t.ExitCode, &t.Error,
		&t.CreatedAt, &t.UpdatedAt, &t.StartedAt, &t.CompletedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, perr.NotFound("task not found")
		}
		return nil, perr.Wrap(err, perr.CodeInternal, "task get failed")
	}
	return &t, nil
}

func (r *taskRepo) Update(ctx context.Context, t *task.Task) error {
	_, err := r.db.ExecContext(ctx, `UPDATE tasks SET 
        sandbox_id=?, status=?, data_path=?, data_encrypted_aes_key=?, data_checksum=?,
        result_path=?, result_encrypted_sender_key=?, exit_code=?, error=?, updated_at=?, started_at=?, completed_at=? WHERE id=?`,
		t.SandboxID, t.Status, t.Data.DataPath, t.Data.EncryptedAESKey, t.Data.Checksum,
		t.Result.ResultPath, t.Result.EncryptedSenderKey, t.ExitCode, t.Error, t.UpdatedAt, t.StartedAt, t.CompletedAt, t.ID,
	)
	if err != nil {
		return perr.Wrap(err, perr.CodeInternal, "task update failed")
	}
	return nil
}

func (r *taskRepo) Delete(ctx context.Context, id task.ID) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM tasks WHERE id=?`, id)
	if err != nil {
		return perr.Wrap(err, perr.CodeInternal, "task delete failed")
	}
	return nil
}

func (r *taskRepo) GetBySandbox(ctx context.Context, sandboxID sandbox.ID) (*task.Task, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, sandbox_id, status, data_path, data_encrypted_aes_key, data_checksum,
        result_path, result_encrypted_sender_key, exit_code, error,
        created_at, updated_at, started_at, completed_at FROM tasks WHERE sandbox_id=? ORDER BY created_at DESC LIMIT 1`, sandboxID)
	var t task.Task
	err := row.Scan(
		&t.ID, &t.SandboxID, &t.Status, &t.Data.DataPath, &t.Data.EncryptedAESKey, &t.Data.Checksum,
		&t.Result.ResultPath, &t.Result.EncryptedSenderKey, &t.ExitCode, &t.Error,
		&t.CreatedAt, &t.UpdatedAt, &t.StartedAt, &t.CompletedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, perr.NotFound("task not found")
		}
		return nil, perr.Wrap(err, perr.CodeInternal, "task get by sandbox failed")
	}
	return &t, nil
}

func (r *taskRepo) ListPending(ctx context.Context) ([]*task.Task, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, sandbox_id, status, data_path, data_encrypted_aes_key, data_checksum,
        result_path, result_encrypted_sender_key, exit_code, error,
        created_at, updated_at, started_at, completed_at FROM tasks WHERE status='PENDING'`)
	if err != nil {
		return nil, perr.Wrap(err, perr.CodeInternal, "task list pending failed")
	}
	defer rows.Close()
	var list []*task.Task
	for rows.Next() {
		var t task.Task
		if err := rows.Scan(
			&t.ID, &t.SandboxID, &t.Status, &t.Data.DataPath, &t.Data.EncryptedAESKey, &t.Data.Checksum,
			&t.Result.ResultPath, &t.Result.EncryptedSenderKey, &t.ExitCode, &t.Error,
			&t.CreatedAt, &t.UpdatedAt, &t.StartedAt, &t.CompletedAt,
		); err != nil {
			return nil, perr.Wrap(err, perr.CodeInternal, "task scan failed")
		}
		list = append(list, &t)
	}
	if rows.Err() != nil {
		return nil, perr.Wrap(rows.Err(), perr.CodeInternal, "task list rows error")
	}
	return list, nil
}

func (r *taskRepo) ListActive(ctx context.Context) ([]*task.Task, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, sandbox_id, status, data_path, data_encrypted_aes_key, data_checksum,
        result_path, result_encrypted_sender_key, exit_code, error,
        created_at, updated_at, started_at, completed_at FROM tasks WHERE status IN ('PREPARING','RUNNING','UPLOADING')`)
	if err != nil {
		return nil, perr.Wrap(err, perr.CodeInternal, "task list active failed")
	}
	defer rows.Close()
	var list []*task.Task
	for rows.Next() {
		var t task.Task
		if err := rows.Scan(
			&t.ID, &t.SandboxID, &t.Status, &t.Data.DataPath, &t.Data.EncryptedAESKey, &t.Data.Checksum,
			&t.Result.ResultPath, &t.Result.EncryptedSenderKey, &t.ExitCode, &t.Error,
			&t.CreatedAt, &t.UpdatedAt, &t.StartedAt, &t.CompletedAt,
		); err != nil {
			return nil, perr.Wrap(err, perr.CodeInternal, "task scan failed")
		}
		list = append(list, &t)
	}
	if rows.Err() != nil {
		return nil, perr.Wrap(rows.Err(), perr.CodeInternal, "task list rows error")
	}
	return list, nil
}
