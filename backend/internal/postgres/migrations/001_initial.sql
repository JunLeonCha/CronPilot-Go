CREATE TABLE workspaces (
  id uuid PRIMARY KEY,
  name text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE users (
  id uuid PRIMARY KEY,
  email text NOT NULL UNIQUE CHECK (email = lower(email)),
  password_hash text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE workspace_members (
  workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  user_id uuid NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
  role text NOT NULL CHECK (role IN ('admin','developer')),
  PRIMARY KEY(workspace_id,user_id)
);
CREATE TABLE sessions (
  token_hash text PRIMARY KEY,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at timestamptz NOT NULL
);
CREATE INDEX sessions_expiry ON sessions(expires_at);
CREATE TABLE verified_domains (
  id uuid PRIMARY KEY,
  workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  hostname text NOT NULL CHECK (hostname = lower(hostname)),
  token text NOT NULL,
  verified_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE(workspace_id,hostname),
  UNIQUE(workspace_id,id)
);
CREATE TABLE schedules (
  id uuid PRIMARY KEY,
  workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  domain_id uuid NOT NULL,
  name varchar(120) NOT NULL CHECK (length(trim(name)) > 0),
  url text NOT NULL,
  method text NOT NULL CHECK (method IN ('GET','POST')),
  interval_seconds integer NOT NULL CHECK (interval_seconds IN (300,900,3600,86400)),
  paused boolean NOT NULL DEFAULT false,
  next_run_at timestamptz NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE(workspace_id,id),
  FOREIGN KEY(workspace_id,domain_id) REFERENCES verified_domains(workspace_id,id)
);
CREATE INDEX schedules_due ON schedules(next_run_at) WHERE NOT paused;
CREATE TABLE executions (
  id uuid PRIMARY KEY,
  workspace_id uuid NOT NULL,
  schedule_id uuid NOT NULL,
  scheduled_for timestamptz NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  status text NOT NULL CHECK (status IN ('PENDING','RUNNING','SUCCEEDED','FAILED')),
  attempt_count integer NOT NULL DEFAULT 0 CHECK (attempt_count BETWEEN 0 AND 3),
  available_at timestamptz NOT NULL,
  claimed_until timestamptz,
  claim_token uuid,
  finished_at timestamptz,
  final_http_status integer NOT NULL DEFAULT 0 CHECK (final_http_status BETWEEN 0 AND 599),
  duration_ms bigint NOT NULL DEFAULT 0 CHECK (duration_ms >= 0),
  last_error text NOT NULL DEFAULT '',
  trigger text NOT NULL CHECK (trigger IN ('scheduled','manual')),
  FOREIGN KEY(workspace_id,schedule_id) REFERENCES schedules(workspace_id,id) ON DELETE CASCADE,
  UNIQUE(schedule_id,scheduled_for),
  UNIQUE(workspace_id,id),
  CHECK ((status = 'RUNNING') = (claimed_until IS NOT NULL AND claim_token IS NOT NULL))
);
CREATE INDEX executions_claimable ON executions(available_at,claimed_until) WHERE status IN ('PENDING','RUNNING');
CREATE INDEX executions_workspace_time ON executions(workspace_id,created_at DESC);
CREATE INDEX executions_history ON executions(workspace_id,scheduled_for DESC,id DESC);
CREATE TABLE execution_attempts (
  id uuid PRIMARY KEY,
  workspace_id uuid NOT NULL,
  execution_id uuid NOT NULL,
  attempt_no integer NOT NULL CHECK (attempt_no BETWEEN 1 AND 3),
  sent_at timestamptz NOT NULL,
  http_status integer NOT NULL DEFAULT 0 CHECK (http_status BETWEEN 0 AND 599),
  duration_ms bigint NOT NULL CHECK (duration_ms >= 0),
  error_code text NOT NULL DEFAULT '',
  FOREIGN KEY(workspace_id,execution_id) REFERENCES executions(workspace_id,id) ON DELETE CASCADE,
  UNIQUE(execution_id,attempt_no)
);
