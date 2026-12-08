package ui

import (
	"context"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestPGReader exercises the pgx reader against a disposable
// Postgres carrying the mirrored Studio schema
// (testdata/pgtest_schema.sql). Without TEST_PG_DSN it skips:
// live legs skip, never fake green.
func TestPGReader(t *testing.T) {
	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" {
		t.Skip("TEST_PG_DSN unset: pg integration NOT RUN")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	tokenHash := HashSessionToken("tok-1")
	expiredHash := HashSessionToken("tok-expired")
	revokedHash := HashSessionToken("tok-revoked")
	seed := []string{
		`DELETE FROM studio.validation_checks`,
		`DELETE FROM studio.validation_runs`,
		`DELETE FROM studio.approval_requests`,
		`DELETE FROM studio.plans`,
		`DELETE FROM studio.intents`,
		`DELETE FROM studio.projects`,
		`DELETE FROM studio.sessions`,
		`INSERT INTO studio.sessions (id, tenant_id, binding_id, token_hash, expires_at)
		 VALUES ('s1', 'tenant-a', 'b1', '` + tokenHash + `', now() + interval '1 hour')`,
		`INSERT INTO studio.projects (tenant_id, id, name) VALUES ('tenant-a', 'p1', 'Desk')`,
		`INSERT INTO studio.intents (tenant_id, id, project_id, title, state)
		 VALUES ('tenant-a', 'i-1', 'p1', 'Handle invoices', 'submitted')`,
		`INSERT INTO studio.plans (tenant_id, id, intent_id, version, summary, state)
		 VALUES ('tenant-a', 'pl-1', 'i-1', 1, 'Two phases', 'proposed')`,
		`INSERT INTO studio.approval_requests
		 (tenant_id, id, project_id, subject_type, subject_id, subject_digest, state, expires_at)
		 VALUES ('tenant-a', 'a-1', 'p1', 'plan', 'pl-1', 'sha256:xyz', 'pending', now() + interval '15 minutes')`,
		`INSERT INTO studio.validation_runs (tenant_id, id, project_id, snapshot_digest, state)
		 VALUES ('tenant-a', 'v-1', 'p1', 'sha256:snap', 'running')`,
		`INSERT INTO studio.validation_checks (tenant_id, run_id, name, verdict)
		 VALUES ('tenant-a', 'v-1', 'admit', 'pass')`,
		`INSERT INTO studio.projects (tenant_id, id, name) VALUES ('tenant-b', 'pb', 'Other')`,
		`INSERT INTO studio.intents (tenant_id, id, project_id, title, state)
		 VALUES ('tenant-b', 'ib', 'pb', 'Other intent', 'submitted')`,
		`INSERT INTO studio.approval_requests
		 (tenant_id, id, project_id, subject_type, subject_id, subject_digest, state, expires_at)
		 VALUES ('tenant-b', 'ab', 'pb', 'intent', 'ib', 'sha256:zzz', 'pending', now() + interval '15 minutes')`,
		`INSERT INTO studio.sessions (id, tenant_id, binding_id, token_hash, expires_at)
		 VALUES ('sx', 'tenant-a', 'b1', '` + expiredHash + `', now() - interval '1 hour')`,
		`INSERT INTO studio.sessions (id, tenant_id, binding_id, token_hash, expires_at)
		 VALUES ('sr', 'tenant-a', 'b1', '` + revokedHash + `', now() + interval '1 hour')`,
		`UPDATE studio.sessions SET revoked_at = now() WHERE id = 'sr'`,
	}
	for _, q := range seed {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("seed %q: %v", q[:40], err)
		}
	}

	r := NewPGReader(pool)

	sess, err := r.LookupSession(ctx, tokenHash)
	if err != nil {
		t.Fatalf("LookupSession: %v", err)
	}
	if sess.TenantID != "tenant-a" || sess.BindingID != "b1" {
		t.Fatalf("session = %+v", sess)
	}
	if _, err := r.LookupSession(ctx, "bogus"); err != ErrNoSession {
		t.Fatalf("bogus token err = %v, want ErrNoSession", err)
	}
	if _, err := r.LookupSession(ctx, expiredHash); err != ErrNoSession {
		t.Fatalf("expired token err = %v, want ErrNoSession", err)
	}
	if _, err := r.LookupSession(ctx, revokedHash); err != ErrNoSession {
		t.Fatalf("revoked token err = %v, want ErrNoSession", err)
	}

	projects, err := r.ListProjects(ctx, "tenant-a")
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if len(projects) != 1 || projects[0].ID != "p1" || projects[0].Name != "Desk" {
		t.Fatalf("projects = %+v", projects)
	}
	for _, p := range projects {
		if p.ID == "pb" {
			t.Fatal("tenant-b project leaked into tenant-a list")
		}
	}

	feed, err := r.LoadFeed(ctx, "tenant-a", "p1")
	if err != nil {
		t.Fatalf("LoadFeed: %v", err)
	}
	if len(feed.Approvals) != 1 || feed.Approvals[0].ID != "a-1" {
		t.Fatalf("approvals = %+v", feed.Approvals)
	}
	if len(feed.Intents) != 1 || feed.Intents[0].Title != "Handle invoices" {
		t.Fatalf("intents = %+v", feed.Intents)
	}
	if len(feed.Plans) != 1 || feed.Plans[0].State != "proposed" {
		t.Fatalf("plans = %+v", feed.Plans)
	}
	if len(feed.Validations) != 1 || feed.Validations[0].State != "running" {
		t.Fatalf("validations = %+v", feed.Validations)
	}
	if len(feed.Validations[0].Checks) != 1 || feed.Validations[0].Checks[0].Name != "admit" {
		t.Fatalf("checks = %+v", feed.Validations[0].Checks)
	}
	for _, a := range feed.Approvals {
		if a.ID == "ab" {
			t.Fatal("tenant-b approval leaked into tenant-a feed")
		}
	}
	for _, in := range feed.Intents {
		if in.ID == "ib" {
			t.Fatal("tenant-b intent leaked into tenant-a feed")
		}
	}
}

// TestLivePageExcludesAppsLineage proves mapping decision (iii)
// against live rows: apps-lineage records exist in the tenant but
// render nowhere on any project page, SOS rows stay under exactly
// one project, and the scope note is present.
func TestLivePageExcludesAppsLineage(t *testing.T) {
	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" {
		t.Skip("TEST_PG_DSN unset: exclusion leg NOT RUN")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()
	tokenHash := HashSessionToken("tok-excl")
	seed := []string{
		`DELETE FROM studio.runs`,
		`DELETE FROM studio.deployments`,
		`DELETE FROM studio.apps`,
		`DELETE FROM studio.approval_requests`,
		`DELETE FROM studio.plans`,
		`DELETE FROM studio.intents`,
		`DELETE FROM studio.projects`,
		`DELETE FROM studio.sessions`,
		`INSERT INTO studio.sessions (id, tenant_id, binding_id, token_hash, expires_at)
		 VALUES ('sx1', 'tenant-x', 'b1', '` + tokenHash + `', now() + interval '1 hour')`,
		`INSERT INTO studio.projects (tenant_id, id, name) VALUES ('tenant-x', 'px-1', 'Scope A')`,
		`INSERT INTO studio.projects (tenant_id, id, name) VALUES ('tenant-x', 'px-2', 'Scope B')`,
		`INSERT INTO studio.intents (tenant_id, id, project_id, title, state)
		 VALUES ('tenant-x', 'ix-1', 'px-1', 'Scoped intent A', 'submitted')`,
		`INSERT INTO studio.intents (tenant_id, id, project_id, title, state)
		 VALUES ('tenant-x', 'ix-2', 'px-2', 'Scoped intent B', 'submitted')`,
		`INSERT INTO studio.plans (tenant_id, id, intent_id, version, summary, state)
		 VALUES ('tenant-x', 'plx-1', 'ix-1', 1, 'Scoped plan', 'proposed')`,
		`INSERT INTO studio.approval_requests
		 (tenant_id, id, project_id, subject_type, subject_id, subject_digest, state, expires_at)
		 VALUES ('tenant-x', 'ax-need', 'px-1', 'plan', 'plx-1', 'sha256:excl', 'pending', now() + interval '15 minutes')`,
		// Apps-lineage decoys: adversarial states (a "succeeded" run
		// must still not land in Done) with unmistakable IDs.
		`INSERT INTO studio.apps (id, tenant_id, slug, name, description, owner_identity)
		 VALUES ('excl-app-1', 'tenant-x', 'excluded-app', 'EXCLUDED-APP-NAME', '', 'tenant-x')`,
		`INSERT INTO studio.deployments (id, tenant_id, app_id, slug, resource_kind, resource_name, status)
		 VALUES ('excl-dep-1', 'tenant-x', 'excl-app-1', 'excluded-app', 'fly-machine', 'mach-1', 'live')`,
		`INSERT INTO studio.runs (id, tenant_id, app_id, spec_hash, workflow_id, status, completed_at)
		 VALUES ('excl-run-1', 'tenant-x', 'excl-app-1', 'sha256:excl', 'wf-1', 'succeeded', now())`,
	}
	for _, q := range seed {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	r := NewPGReader(pool)
	// Exactly-one-project: each feed carries only its own rows.
	for _, want := range []struct{ proj, intent string }{
		{"px-1", "ix-1"}, {"px-2", "ix-2"},
	} {
		feed, err := r.LoadFeed(ctx, "tenant-x", want.proj)
		if err != nil {
			t.Fatalf("LoadFeed %s: %v", want.proj, err)
		}
		if len(feed.Intents) != 1 || feed.Intents[0].ID != want.intent {
			t.Fatalf("feed %s intents = %+v, want exactly [%s]", want.proj, feed.Intents, want.intent)
		}
		for _, in := range feed.Intents {
			if in.ProjectID != want.proj {
				t.Fatalf("intent %s escaped into %s", in.ID, want.proj)
			}
		}
	}
	srv := NewServer(r, "http://127.0.0.1:8080")
	h := srv.Handler()
	code, body := get(t, h, "/p/px-1", "tok-excl")
	if code != http.StatusOK {
		t.Fatalf("code = %d, want 200", code)
	}
	for _, want := range []string{"Scoped intent A", "Review plan plx-1", "have no project mapping"} {
		if !strings.Contains(body, want) {
			t.Fatalf("page missing %q", want)
		}
	}
	for _, absent := range []string{"excl-app-1", "EXCLUDED-APP-NAME", "excl-dep-1", "excl-run-1", "Scoped intent B"} {
		if strings.Contains(body, absent) {
			t.Fatalf("page leaks %q", absent)
		}
	}
}

// TestLiveDoneBucketRendersDecisions proves the Done bucket over
// live rows: decided approvals and finished validations render
// with receipt times, failed states keep their real styling and
// never read as success.
func TestLiveDoneBucketRendersDecisions(t *testing.T) {
	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" {
		t.Skip("TEST_PG_DSN unset: done-bucket leg NOT RUN")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()
	tokenHash := HashSessionToken("tok-done")
	seed := []string{
		`DELETE FROM studio.validation_checks`,
		`DELETE FROM studio.validation_runs`,
		`DELETE FROM studio.approval_requests`,
		`DELETE FROM studio.plans`,
		`DELETE FROM studio.intents`,
		`DELETE FROM studio.projects`,
		`DELETE FROM studio.sessions`,
		`INSERT INTO studio.sessions (id, tenant_id, binding_id, token_hash, expires_at)
		 VALUES ('sd1', 'tenant-d', 'b1', '` + tokenHash + `', now() + interval '1 hour')`,
		`INSERT INTO studio.projects (tenant_id, id, name) VALUES ('tenant-d', 'pd-1', 'Done Project')`,
		`INSERT INTO studio.approval_requests
		 (tenant_id, id, project_id, subject_type, subject_id, subject_digest, state, approver, decided_at, expires_at)
		 VALUES ('tenant-d', 'dd-1', 'pd-1', 'intent', 'id-1', 'sha256:done', 'approved', 'owner:a', now(), now() + interval '15 minutes')`,
		`INSERT INTO studio.validation_runs (tenant_id, id, project_id, snapshot_digest, validator_set, state, started_at, finished_at)
		 VALUES ('tenant-d', 'vd-pass', 'pd-1', 'sha256:snap', 'default', 'passed', now() - interval '1 hour', now())`,
		`INSERT INTO studio.validation_runs (tenant_id, id, project_id, snapshot_digest, validator_set, state, started_at, finished_at)
		 VALUES ('tenant-d', 'vd-fail', 'pd-1', 'sha256:snap', 'default', 'failed', now() - interval '2 hours', now() - interval '1 hour')`,
		`INSERT INTO studio.validation_checks (tenant_id, run_id, name, verdict)
		 VALUES ('tenant-d', 'vd-fail', 'admit', 'fail')`,
	}
	for _, q := range seed {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	srv := NewServer(NewPGReader(pool), "http://127.0.0.1:8080")
	code, body := get(t, srv.Handler(), "/p/pd-1", "tok-done")
	if code != http.StatusOK {
		t.Fatalf("code = %d, want 200", code)
	}
	for _, want := range []string{
		"Review intent id-1", // decided approval receipt
		"Validation vd-pass", // passed run receipt
		"Validation vd-fail", // failed run receipt
		`badge failed`,       // failed keeps failure styling
		"Decided by",         // approver disclosed
		"Check admit",        // failing check disclosed
		"Done today",         // bucket header
		"UTC day",            // boundary label (P3)
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("done page missing %q", want)
		}
	}
	if strings.Contains(body, "badge passed") || strings.Contains(body, "badge approved") {
		t.Fatal("success states must not carry badges")
	}
}

func TestInTenantIsReadOnly(t *testing.T) {
	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" {
		t.Skip("TEST_PG_DSN unset: read-only leg NOT RUN")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()
	_, _ = pool.Exec(ctx, `DELETE FROM studio.projects WHERE id = 'probe-readonly'`)
	r := NewPGReader(pool)
	err = r.inTenant(ctx, "tenant-a", func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx,
			`INSERT INTO studio.projects (tenant_id, id, name) VALUES ('tenant-a', 'probe-readonly', 'x')`)
		return err
	})
	_, _ = pool.Exec(ctx, `DELETE FROM studio.projects WHERE id = 'probe-readonly'`)
	if err == nil {
		t.Fatal("write inside inTenant succeeded; transactions must be read-only")
	}
	if !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("err = %v, want read-only violation", err)
	}
}
