-- Test schema for miniapp-studio-ui integration tests.
-- Mirrors production Studio DDL (column names, types, constraints)
-- for exactly the tables/columns the UI reads. Source migrations
-- noted per object. RLS, policies, roles, and grants are omitted:
-- the test role is a superuser and RLS is covered by Studio's own
-- suite. Drift risk: if Studio renames a queried column, the
-- integration test fails loudly here. Keep in sync by hand.

CREATE SCHEMA IF NOT EXISTS studio;

-- 000002 (sessions + lookup function, body verbatim).
CREATE TABLE studio.sessions (
  id          TEXT NOT NULL PRIMARY KEY,
  tenant_id   TEXT NOT NULL,
  binding_id  TEXT NOT NULL,
  token_hash  TEXT NOT NULL UNIQUE,
  expires_at  TIMESTAMPTZ NOT NULL,
  revoked_at  TIMESTAMPTZ,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE OR REPLACE FUNCTION studio.session_lookup(p_token_hash TEXT)
RETURNS TABLE (id TEXT, tenant_id TEXT, binding_id TEXT, expires_at TIMESTAMPTZ)
LANGUAGE sql STABLE SECURITY DEFINER
AS $$
  SELECT s.id, s.tenant_id, s.binding_id, s.expires_at
  FROM studio.sessions AS s
  WHERE s.token_hash = p_token_hash
    AND s.revoked_at IS NULL
    AND s.expires_at > now()
$$;

-- 000002 (session_create, adapted: the operator-row EXISTS guard is
-- dropped — no operators table in this mirror; production keeps it.
-- Used by session-mint self-tests only; production issuance is
-- owner-terminal).
CREATE OR REPLACE FUNCTION studio.session_create(
  p_id TEXT, p_token_hash TEXT, p_tenant_id TEXT, p_binding_id TEXT, p_expires_at TIMESTAMPTZ)
RETURNS TEXT
LANGUAGE sql VOLATILE SECURITY DEFINER
AS $$
  INSERT INTO studio.sessions AS s (id, tenant_id, binding_id, token_hash, expires_at)
  SELECT p_id, p_tenant_id, p_binding_id, p_token_hash, p_expires_at
  WHERE p_expires_at > now()
  AND p_expires_at <= now() + INTERVAL '30 days'
  RETURNING s.id
$$;

-- 000055 (projects, intents, plans) + 000056/000057 columns.
CREATE TABLE studio.projects (
  tenant_id  TEXT NOT NULL,
  id         TEXT NOT NULL,
  name       TEXT NOT NULL CHECK (name <> '' AND length(name) <= 128),
  workspace  TEXT NOT NULL DEFAULT '',
  profile    TEXT NOT NULL DEFAULT 'local',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  version    BIGINT NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id)
);
CREATE TABLE studio.intents (
  tenant_id    TEXT NOT NULL,
  id           TEXT NOT NULL,
  project_id   TEXT NOT NULL,
  title        TEXT NOT NULL CHECK (title <> '' AND length(title) <= 200),
  narrative    TEXT NOT NULL DEFAULT '',
  business_ctx JSONB NOT NULL DEFAULT '{}'::jsonb,
  contract_rev TEXT NOT NULL DEFAULT 'studio-plan/v1',
  ir           JSONB NOT NULL DEFAULT '{}'::jsonb,
  state        TEXT NOT NULL DEFAULT 'submitted',
  digest       TEXT NOT NULL DEFAULT '',
  idempotency_key TEXT,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  version      BIGINT NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id)
);
CREATE TABLE studio.plans (
  tenant_id    TEXT NOT NULL,
  id           TEXT NOT NULL,
  intent_id    TEXT NOT NULL,
  version      BIGINT NOT NULL DEFAULT 1,
  markdown     TEXT NOT NULL DEFAULT '',
  plan_digest  TEXT NOT NULL DEFAULT '',
  classes      TEXT[] NOT NULL DEFAULT '{}',
  capabilities TEXT[] NOT NULL DEFAULT '{}',
  budget_minor BIGINT,
  summary      TEXT NOT NULL DEFAULT '',
  state        TEXT NOT NULL DEFAULT 'draft',
  idempotency_key TEXT,
  contract_rev TEXT NOT NULL DEFAULT 'studio-plan/v1',
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id)
);

-- 000058 (approval_requests, verbatim columns).
CREATE TABLE studio.approval_requests (
  tenant_id      TEXT NOT NULL,
  id             TEXT NOT NULL,
  project_id     TEXT NOT NULL,
  subject_type   TEXT NOT NULL,
  subject_id     TEXT NOT NULL,
  subject_digest TEXT NOT NULL CHECK (subject_digest <> ''),
  scopes         TEXT[] NOT NULL DEFAULT '{}',
  state          TEXT NOT NULL DEFAULT 'pending',
  approver       TEXT NOT NULL DEFAULT '',
  decided_at     TIMESTAMPTZ,
  expires_at     TIMESTAMPTZ NOT NULL,
  idempotency_key TEXT,
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id)
);

-- 000060 (source_snapshots, verbatim columns; the UI reads it only
-- indirectly, but the dev seed verb writes it).
CREATE TABLE studio.source_snapshots (
  tenant_id          TEXT NOT NULL,
  digest             TEXT NOT NULL,
  project_id         TEXT NOT NULL,
  plan_id            TEXT NOT NULL,
  plan_version       BIGINT NOT NULL,
  manifest           JSONB NOT NULL,
  derived_fingerprint TEXT NOT NULL DEFAULT '',
  derived_contract   JSONB NOT NULL DEFAULT '{}'::jsonb,
  file_count         INTEGER NOT NULL,
  created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
  idempotency_key TEXT,
  PRIMARY KEY (tenant_id, digest),
  CONSTRAINT snapshots_digest CHECK (digest LIKE 'sha256:%' AND length(digest) = 71),
  CONSTRAINT snapshots_version CHECK (plan_version >= 1),
  CONSTRAINT snapshots_files CHECK (file_count >= 0)
);

-- 000061 (validation_runs + checks, verbatim columns).
CREATE TABLE studio.validation_runs (
  tenant_id      TEXT NOT NULL,
  id             TEXT NOT NULL,
  project_id     TEXT NOT NULL,
  snapshot_digest TEXT NOT NULL,
  validator_set  TEXT NOT NULL DEFAULT 'default',
  state          TEXT NOT NULL DEFAULT 'queued',
  validators     JSONB NOT NULL DEFAULT '[]'::jsonb,
  started_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  finished_at    TIMESTAMPTZ,
  idempotency_key TEXT,
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id)
);
CREATE TABLE studio.validation_checks (
  tenant_id TEXT NOT NULL,
  run_id    TEXT NOT NULL,
  name      TEXT NOT NULL CHECK (name <> ''),
  version   TEXT NOT NULL DEFAULT '',
  verdict   TEXT NOT NULL CHECK (verdict IN ('pass', 'fail')),
  evidence  JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, run_id, name)
);

-- 000002 (apps, deployments, runs: exclusion-fixture tables for the
-- mapping-decision (iii) live test. Verbatim columns; FKs, indexes,
-- policies, and grants omitted per mirror convention. The UI never
-- reads these tables — the test proves seeded rows render nowhere.)
CREATE TABLE studio.apps (
  id             TEXT NOT NULL PRIMARY KEY,
  tenant_id      TEXT NOT NULL,
  slug           TEXT NOT NULL,
  name           TEXT NOT NULL,
  description    TEXT NOT NULL DEFAULT '',
  owner_identity TEXT NOT NULL,
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, slug)
);
CREATE TABLE studio.deployments (
  id            TEXT NOT NULL PRIMARY KEY,
  tenant_id     TEXT NOT NULL,
  app_id        TEXT NOT NULL,
  slug          TEXT NOT NULL,
  resource_kind TEXT NOT NULL,
  resource_name TEXT NOT NULL,
  resource_id   TEXT NOT NULL DEFAULT '',
  url           TEXT NOT NULL DEFAULT '',
  status        TEXT NOT NULL,
  spec_hash     TEXT NOT NULL DEFAULT '',
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, app_id)
);
CREATE TABLE studio.runs (
  id          TEXT NOT NULL PRIMARY KEY,
  tenant_id   TEXT NOT NULL,
  app_id      TEXT NOT NULL,
  spec_hash   TEXT NOT NULL,
  workflow_id TEXT NOT NULL,
  status      TEXT NOT NULL,
  result      JSONB,
  error       TEXT NOT NULL DEFAULT '',
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  completed_at TIMESTAMPTZ
);
