package ui

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PGReader is the production Reader over a Studio app-role pool.
// Every tenant-scoped call runs inside a transaction that arms
// app.tenant_id first, mirroring store.InTenantTx; forced RLS
// keeps each session inside its own tenant rows.
type PGReader struct {
	pool *pgxpool.Pool
}

// NewPGReader returns a Reader over pool. Pool must use the
// application role: it executes session_lookup and reads tenant
// rows, nothing more.
func NewPGReader(pool *pgxpool.Pool) *PGReader {
	return &PGReader{pool: pool}
}

// LookupSession resolves one token hash through the SECURITY
// DEFINER studio.session_lookup function (000002/000009).
func (r *PGReader) LookupSession(ctx context.Context, tokenHash string) (Session, error) {
	var out Session
	err := r.pool.QueryRow(ctx,
		`SELECT id, tenant_id, binding_id, expires_at FROM studio.session_lookup($1)`,
		tokenHash,
	).Scan(&out.ID, &out.TenantID, &out.BindingID, &out.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrNoSession
	}
	if err != nil {
		return Session{}, fmt.Errorf("ui: lookup session: %w", err)
	}
	return out, nil
}

// ListProjects returns the tenant's SOS projects, newest first.
func (r *PGReader) ListProjects(ctx context.Context, tenant string) ([]Project, error) {
	var out []Project
	err := r.inTenant(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx,
			`SELECT id, name FROM studio.projects WHERE tenant_id = $1 ORDER BY created_at DESC`,
			tenant)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var p Project
			if err := rows.Scan(&p.ID, &p.Name); err != nil {
				return err
			}
			out = append(out, p)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("ui: list projects: %w", err)
	}
	return out, nil
}

// LoadFeed loads every project-scoped row the page renders:
// approvals, intents, plans, validation runs with their checks.
func (r *PGReader) LoadFeed(ctx context.Context, tenant, project string) (ProjectFeed, error) {
	var feed ProjectFeed
	err := r.inTenant(ctx, tenant, func(tx pgx.Tx) error {
		var err error
		if feed.Approvals, err = loadApprovals(ctx, tx, tenant, project); err != nil {
			return err
		}
		if feed.Intents, err = loadIntents(ctx, tx, tenant, project); err != nil {
			return err
		}
		if feed.Plans, err = loadPlans(ctx, tx, tenant, project); err != nil {
			return err
		}
		if feed.Validations, err = loadValidations(ctx, tx, tenant, project); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return ProjectFeed{}, fmt.Errorf("ui: load feed: %w", err)
	}
	return feed, nil
}

func (r *PGReader) inTenant(ctx context.Context, tenant string, fn func(pgx.Tx) error) error {
	if tenant == "" {
		return fmt.Errorf("ui: tenant is required")
	}
	// Read-only transactions: a future bug cannot write through this
	// reader even if it tries — Postgres refuses.
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// set_config(..., true) is transaction-local SET LOCAL with a
	// bind parameter; mirrors Studio store.InTenantTx exactly.
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenant); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func loadApprovals(ctx context.Context, tx pgx.Tx, tenant, project string) ([]ApprovalRow, error) {
	rows, err := tx.Query(ctx,
		`SELECT id, project_id, subject_type, subject_id, subject_digest, scopes,
		        state, approver, decided_at, expires_at, created_at, updated_at
		 FROM studio.approval_requests
		 WHERE tenant_id = $1 AND project_id = $2
		 ORDER BY created_at DESC`,
		tenant, project)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ApprovalRow
	for rows.Next() {
		var a ApprovalRow
		if err := rows.Scan(&a.ID, &a.ProjectID, &a.SubjectType, &a.SubjectID,
			&a.Digest, &a.Scopes, &a.State, &a.Approver, &a.DecidedAt,
			&a.ExpiresAt, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func loadIntents(ctx context.Context, tx pgx.Tx, tenant, project string) ([]IntentRow, error) {
	rows, err := tx.Query(ctx,
		`SELECT id, project_id, title, state, created_at, updated_at
		 FROM studio.intents
		 WHERE tenant_id = $1 AND project_id = $2
		 ORDER BY created_at DESC`,
		tenant, project)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IntentRow
	for rows.Next() {
		var r IntentRow
		if err := rows.Scan(&r.ID, &r.ProjectID, &r.Title, &r.State, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func loadPlans(ctx context.Context, tx pgx.Tx, tenant, project string) ([]PlanRow, error) {
	rows, err := tx.Query(ctx,
		`SELECT p.id, i.project_id, p.intent_id, p.version, p.summary, p.state,
		        p.created_at, p.updated_at
		 FROM studio.plans AS p
		 JOIN studio.intents AS i
		   ON i.tenant_id = p.tenant_id AND i.id = p.intent_id
		 WHERE p.tenant_id = $1 AND i.project_id = $2
		 ORDER BY p.created_at DESC`,
		tenant, project)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PlanRow
	for rows.Next() {
		var p PlanRow
		if err := rows.Scan(&p.ID, &p.ProjectID, &p.IntentID, &p.Version,
			&p.Summary, &p.State, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func loadValidations(ctx context.Context, tx pgx.Tx, tenant, project string) ([]ValidationRow, error) {
	rows, err := tx.Query(ctx,
		`SELECT id, project_id, snapshot_digest, validator_set, state, started_at, finished_at
		 FROM studio.validation_runs
		 WHERE tenant_id = $1 AND project_id = $2
		 ORDER BY started_at DESC`,
		tenant, project)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ValidationRow
	for rows.Next() {
		var v ValidationRow
		if err := rows.Scan(&v.ID, &v.ProjectID, &v.SnapshotDigest, &v.ValidatorSet,
			&v.State, &v.StartedAt, &v.FinishedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		checks, err := tx.Query(ctx,
			`SELECT name, verdict FROM studio.validation_checks
			 WHERE tenant_id = $1 AND run_id = $2 ORDER BY name`,
			tenant, out[i].ID)
		if err != nil {
			return nil, err
		}
		for checks.Next() {
			var c ValidationCheck
			if err := checks.Scan(&c.Name, &c.Verdict); err != nil {
				checks.Close()
				return nil, err
			}
			out[i].Checks = append(out[i].Checks, c)
		}
		cerr := checks.Err()
		checks.Close()
		if cerr != nil {
			return nil, cerr
		}
	}
	return out, nil
}
