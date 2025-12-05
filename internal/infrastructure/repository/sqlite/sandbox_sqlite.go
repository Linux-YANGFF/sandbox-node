package sqlite

import (
	"context"
	"database/sql"

	"github.com/privcalc/sandbox-node/internal/domain/sandbox"
	perr "github.com/privcalc/sandbox-node/pkg/errors"
)

type sandboxRepo struct {
	db *sql.DB
}

func NewSandboxRepository(db *sql.DB) sandbox.Repository {
	return &sandboxRepo{db: db}
}

func (r *sandboxRepo) Create(ctx context.Context, s *sandbox.Sandbox) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO sandboxes(
        id, workspace_id, type, status, artifact_id,
        resources_cpu, resources_memory, resources_storage,
        runtime_class, pod_name, pod_namespace, node_name, pod_ip,
        created_at, updated_at, started_at, completed_at, exit_code, error
    ) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		s.ID, s.WorkspaceID, s.Type, s.Status, s.ArtifactID,
		s.Resources.CPU, s.Resources.Memory, s.Resources.Storage,
		s.RuntimeClass, s.Pod.PodName, s.Pod.Namespace, s.Pod.NodeName, s.Pod.PodIP,
		s.CreatedAt, s.UpdatedAt, s.StartedAt, s.CompletedAt, s.ExitCode, s.Error,
	)
	if err != nil {
		return perr.Wrap(err, perr.CodeInternal, "sandbox create failed")
	}
	return nil
}

func (r *sandboxRepo) Get(ctx context.Context, id sandbox.ID) (*sandbox.Sandbox, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, workspace_id, type, status, artifact_id,
        resources_cpu, resources_memory, resources_storage,
        runtime_class, pod_name, pod_namespace, node_name, pod_ip,
        created_at, updated_at, started_at, completed_at, exit_code, error FROM sandboxes WHERE id=?`, id)

	var s sandbox.Sandbox
	var resCPU, resMem, resStor string
	var podName, podNS, nodeName, podIP string
	err := row.Scan(
		&s.ID, &s.WorkspaceID, &s.Type, &s.Status, &s.ArtifactID,
		&resCPU, &resMem, &resStor,
		&s.RuntimeClass, &podName, &podNS, &nodeName, &podIP,
		&s.CreatedAt, &s.UpdatedAt, &s.StartedAt, &s.CompletedAt, &s.ExitCode, &s.Error,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, perr.NotFound("sandbox not found")
		}
		return nil, perr.Wrap(err, perr.CodeInternal, "sandbox get failed")
	}
	s.Resources = sandbox.Resources{CPU: resCPU, Memory: resMem, Storage: resStor}
	s.Pod = sandbox.PodInfo{PodName: podName, Namespace: podNS, NodeName: nodeName, PodIP: podIP}
	return &s, nil
}

func (r *sandboxRepo) Update(ctx context.Context, s *sandbox.Sandbox) error {
	_, err := r.db.ExecContext(ctx, `UPDATE sandboxes SET 
        workspace_id=?, type=?, status=?, artifact_id=?,
        resources_cpu=?, resources_memory=?, resources_storage=?,
        runtime_class=?, pod_name=?, pod_namespace=?, node_name=?, pod_ip=?,
        updated_at=?, started_at=?, completed_at=?, exit_code=?, error=? WHERE id=?`,
		s.WorkspaceID, s.Type, s.Status, s.ArtifactID,
		s.Resources.CPU, s.Resources.Memory, s.Resources.Storage,
		s.RuntimeClass, s.Pod.PodName, s.Pod.Namespace, s.Pod.NodeName, s.Pod.PodIP,
		s.UpdatedAt, s.StartedAt, s.CompletedAt, s.ExitCode, s.Error, s.ID,
	)
	if err != nil {
		return perr.Wrap(err, perr.CodeInternal, "sandbox update failed")
	}
	return nil
}

func (r *sandboxRepo) Delete(ctx context.Context, id sandbox.ID) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM sandboxes WHERE id=?`, id)
	if err != nil {
		return perr.Wrap(err, perr.CodeInternal, "sandbox delete failed")
	}
	return nil
}

func (r *sandboxRepo) List(ctx context.Context, workspaceID string) ([]*sandbox.Sandbox, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, workspace_id, type, status, artifact_id,
        resources_cpu, resources_memory, resources_storage,
        runtime_class, pod_name, pod_namespace, node_name, pod_ip,
        created_at, updated_at, started_at, completed_at, exit_code, error FROM sandboxes WHERE workspace_id=?`, workspaceID)
	if err != nil {
		return nil, perr.Wrap(err, perr.CodeInternal, "sandbox list failed")
	}
	defer rows.Close()
	var list []*sandbox.Sandbox
	for rows.Next() {
		var s sandbox.Sandbox
		var resCPU, resMem, resStor string
		var podName, podNS, nodeName, podIP string
		if err := rows.Scan(
			&s.ID, &s.WorkspaceID, &s.Type, &s.Status, &s.ArtifactID,
			&resCPU, &resMem, &resStor,
			&s.RuntimeClass, &podName, &podNS, &nodeName, &podIP,
			&s.CreatedAt, &s.UpdatedAt, &s.StartedAt, &s.CompletedAt, &s.ExitCode, &s.Error,
		); err != nil {
			return nil, perr.Wrap(err, perr.CodeInternal, "sandbox scan failed")
		}
		s.Resources = sandbox.Resources{CPU: resCPU, Memory: resMem, Storage: resStor}
		s.Pod = sandbox.PodInfo{PodName: podName, Namespace: podNS, NodeName: nodeName, PodIP: podIP}
		list = append(list, &s)
	}
	if rows.Err() != nil {
		return nil, perr.Wrap(rows.Err(), perr.CodeInternal, "sandbox list rows error")
	}
	return list, nil
}

func (r *sandboxRepo) ListByStatus(ctx context.Context, status sandbox.Status) ([]*sandbox.Sandbox, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, workspace_id, type, status, artifact_id,
        resources_cpu, resources_memory, resources_storage,
        runtime_class, pod_name, pod_namespace, node_name, pod_ip,
        created_at, updated_at, started_at, completed_at, exit_code, error FROM sandboxes WHERE status=?`, status)
	if err != nil {
		return nil, perr.Wrap(err, perr.CodeInternal, "sandbox list by status failed")
	}
	defer rows.Close()
	var list []*sandbox.Sandbox
	for rows.Next() {
		var s sandbox.Sandbox
		var resCPU, resMem, resStor string
		var podName, podNS, nodeName, podIP string
		if err := rows.Scan(
			&s.ID, &s.WorkspaceID, &s.Type, &s.Status, &s.ArtifactID,
			&resCPU, &resMem, &resStor,
			&s.RuntimeClass, &podName, &podNS, &nodeName, &podIP,
			&s.CreatedAt, &s.UpdatedAt, &s.StartedAt, &s.CompletedAt, &s.ExitCode, &s.Error,
		); err != nil {
			return nil, perr.Wrap(err, perr.CodeInternal, "sandbox scan failed")
		}
		s.Resources = sandbox.Resources{CPU: resCPU, Memory: resMem, Storage: resStor}
		s.Pod = sandbox.PodInfo{PodName: podName, Namespace: podNS, NodeName: nodeName, PodIP: podIP}
		list = append(list, &s)
	}
	if rows.Err() != nil {
		return nil, perr.Wrap(rows.Err(), perr.CodeInternal, "sandbox list rows error")
	}
	return list, nil
}

func (r *sandboxRepo) ListActive(ctx context.Context) ([]*sandbox.Sandbox, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, workspace_id, type, status, artifact_id,
        resources_cpu, resources_memory, resources_storage,
        runtime_class, pod_name, pod_namespace, node_name, pod_ip,
        created_at, updated_at, started_at, completed_at, exit_code, error FROM sandboxes WHERE status NOT IN ('SUCCESS','FAILED','STOPPED','DELETED')`)
	if err != nil {
		return nil, perr.Wrap(err, perr.CodeInternal, "sandbox list active failed")
	}
	defer rows.Close()
	var list []*sandbox.Sandbox
	for rows.Next() {
		var s sandbox.Sandbox
		var resCPU, resMem, resStor string
		var podName, podNS, nodeName, podIP string
		if err := rows.Scan(
			&s.ID, &s.WorkspaceID, &s.Type, &s.Status, &s.ArtifactID,
			&resCPU, &resMem, &resStor,
			&s.RuntimeClass, &podName, &podNS, &nodeName, &podIP,
			&s.CreatedAt, &s.UpdatedAt, &s.StartedAt, &s.CompletedAt, &s.ExitCode, &s.Error,
		); err != nil {
			return nil, perr.Wrap(err, perr.CodeInternal, "sandbox scan failed")
		}
		s.Resources = sandbox.Resources{CPU: resCPU, Memory: resMem, Storage: resStor}
		s.Pod = sandbox.PodInfo{PodName: podName, Namespace: podNS, NodeName: nodeName, PodIP: podIP}
		list = append(list, &s)
	}
	if rows.Err() != nil {
		return nil, perr.Wrap(rows.Err(), perr.CodeInternal, "sandbox list rows error")
	}
	return list, nil
}
