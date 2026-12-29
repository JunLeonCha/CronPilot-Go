-- Usage survives schedule/history deletion, so quotas cannot be reset by CRUD.
-- IDs deliberately have no foreign key to executions. Only workspace deletion
-- removes its usage ledger; normal mutations prune events outside the hour.
CREATE TABLE workspace_execution_events (
  id uuid PRIMARY KEY,
  workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  created_at timestamptz NOT NULL
);
CREATE INDEX workspace_execution_events_hour ON workspace_execution_events(workspace_id,created_at);
INSERT INTO workspace_execution_events(id,workspace_id,created_at)
SELECT id,workspace_id,created_at FROM executions;
