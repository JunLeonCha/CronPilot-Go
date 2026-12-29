// Package postgres implements the application persistence port with tenant-scoped
// queries and short transactions. Network calls never run inside these transactions.
package postgres

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"strings"
	"time"

	"cronpilot/internal/application"
	"cronpilot/internal/domain"
	"cronpilot/internal/postgres/dbsql"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrations embed.FS

type Store struct{ pool *pgxpool.Pool }

var _ application.Store = (*Store)(nil)

func New(ctx context.Context, url string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("database configuration: %w", err)
	}
	cfg.MaxConns = 12
	cfg.ConnConfig.ConnectTimeout = 5 * time.Second
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "10000"
	cfg.ConnConfig.RuntimeParams["lock_timeout"] = "5000"
	cfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = "15000"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("database unavailable: %w", err)
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() { s.pool.Close() }
func (s *Store) Ready(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return s.pool.Ping(ctx)
}

func (s *Store) Migrate(ctx context.Context) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(730148211)"); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "CREATE TABLE IF NOT EXISTS schema_migrations (version text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())"); err != nil {
		return err
	}
	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		var exists bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=$1)", entry.Name()).Scan(&exists); err != nil {
			return err
		}
		if exists {
			continue
		}
		body, err := migrations.ReadFile("migrations/" + entry.Name())
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, string(body)); err != nil {
			return fmt.Errorf("migration %s: %w", entry.Name(), err)
		}
		if _, err := tx.Exec(ctx, "INSERT INTO schema_migrations(version) VALUES($1)", entry.Name()); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func mapError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Fail("NOT_FOUND", "Ressource introuvable.")
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return domain.Fail("CONFLICT", "Cette ressource existe déjà.")
		case "23503", "22P02":
			return domain.Fail("NOT_FOUND", "Ressource introuvable.")
		case "23514", "22001":
			return domain.Fail("VALIDATION", "Les données ne respectent pas les contraintes.")
		case "40001", "40P01", "55P03":
			return domain.Fail("CONFLICT", "Opération concurrente, veuillez réessayer.")
		}
	}
	return err
}

type scanner interface{ Scan(...any) error }

const userColumns = "u.id,u.email,w.id,w.name,m.role"

func scanUser(row scanner) (domain.User, error) {
	var u domain.User
	err := row.Scan(&u.ID, &u.Email, &u.WorkspaceID, &u.WorkspaceName, &u.Role)
	return u, mapError(err)
}

func (s *Store) Register(ctx context.Context, email, passwordHash, workspaceName string) (domain.User, error) {
	u := domain.User{ID: domain.NewID(), Email: strings.ToLower(email), WorkspaceID: domain.NewID(), WorkspaceName: workspaceName, Role: "admin"}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.User{}, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "INSERT INTO users(id,email,password_hash) VALUES($1,$2,$3)", u.ID, u.Email, passwordHash); err != nil {
		return domain.User{}, mapError(err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO workspaces(id,name) VALUES($1,$2)", u.WorkspaceID, u.WorkspaceName); err != nil {
		return domain.User{}, mapError(err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO workspace_members(workspace_id,user_id,role) VALUES($1,$2,'admin')", u.WorkspaceID, u.ID); err != nil {
		return domain.User{}, mapError(err)
	}
	return u, mapError(tx.Commit(ctx))
}

func (s *Store) Credentials(ctx context.Context, email string) (domain.User, string, error) {
	row, err := dbsql.New(s.pool).GetCredentials(ctx, strings.ToLower(email))
	u := domain.User{ID: row.ID, Email: row.Email, WorkspaceID: row.WorkspaceID, WorkspaceName: row.WorkspaceName, Role: row.Role}
	return u, row.PasswordHash, mapError(err)
}

func (s *Store) CreateSession(ctx context.Context, userID, hash string, expires time.Time) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// Expired tokens are pruned during authentication writes, with no cron requirement.
	if err = dbsql.New(tx).DeleteExpiredSessions(ctx); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO sessions(token_hash,user_id,expires_at) VALUES($1,$2,$3)", hash, userID, expires); err != nil {
		return mapError(err)
	}
	return tx.Commit(ctx)
}

func (s *Store) Session(ctx context.Context, hash string) (domain.User, error) {
	u, err := scanUser(s.pool.QueryRow(ctx, "SELECT "+userColumns+" FROM sessions ss JOIN users u ON u.id=ss.user_id JOIN workspace_members m ON m.user_id=u.id JOIN workspaces w ON w.id=m.workspace_id WHERE ss.token_hash=$1 AND ss.expires_at>now()", hash))
	var f *domain.Fault
	if errors.As(err, &f) && f.Code == "NOT_FOUND" {
		return domain.User{}, domain.Fail("UNAUTHORIZED", "Connectez-vous pour continuer.")
	}
	return u, err
}

func (s *Store) DeleteSession(ctx context.Context, hash string) error {
	return dbsql.New(s.pool).DeleteSession(ctx, hash)
}

const domainColumns = "id,workspace_id,hostname,token,verified_at,created_at"

func scanDomain(row scanner) (domain.Domain, error) {
	var d domain.Domain
	err := row.Scan(&d.ID, &d.WorkspaceID, &d.Hostname, &d.Token, &d.VerifiedAt, &d.CreatedAt)
	return d, mapError(err)
}

func (s *Store) ListDomains(ctx context.Context, ws string) ([]domain.Domain, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+domainColumns+" FROM verified_domains WHERE workspace_id=$1 ORDER BY created_at,id LIMIT 100", ws)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	items := make([]domain.Domain, 0)
	for rows.Next() {
		d, err := scanDomain(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, d)
	}
	return items, rows.Err()
}

func (s *Store) CreateDomain(ctx context.Context, d domain.Domain) (domain.Domain, error) {
	if d.ID == "" {
		d.ID = domain.NewID()
	}
	// Domain quota bounds challenge storage as well as all list endpoints.
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return d, err
	}
	defer tx.Rollback(ctx)
	if err := lockWorkspace(ctx, tx, d.WorkspaceID); err != nil {
		return d, err
	}
	var count int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM verified_domains WHERE workspace_id=$1", d.WorkspaceID).Scan(&count); err != nil {
		return d, err
	}
	if count >= 100 {
		return d, domain.Fail("QUOTA_EXCEEDED", "Limite de 100 domaines atteinte.")
	}
	d, err = scanDomain(tx.QueryRow(ctx, "INSERT INTO verified_domains(id,workspace_id,hostname,token) VALUES($1,$2,$3,$4) RETURNING "+domainColumns, d.ID, d.WorkspaceID, d.Hostname, d.Token))
	if err != nil {
		return d, err
	}
	return d, mapError(tx.Commit(ctx))
}

func (s *Store) GetDomain(ctx context.Context, ws, id string) (domain.Domain, error) {
	return scanDomain(s.pool.QueryRow(ctx, "SELECT "+domainColumns+" FROM verified_domains WHERE workspace_id=$1 AND id=$2", ws, id))
}

func (s *Store) VerifyDomain(ctx context.Context, ws, id string, at time.Time) error {
	ct, err := s.pool.Exec(ctx, "UPDATE verified_domains SET verified_at=$3 WHERE workspace_id=$1 AND id=$2", ws, id, at)
	if err != nil {
		return mapError(err)
	}
	if ct.RowsAffected() == 0 {
		return domain.Fail("NOT_FOUND", "Domaine introuvable.")
	}
	return nil
}

const scheduleColumns = "id,workspace_id,domain_id,name,url,method,interval_seconds,paused,next_run_at,created_at,version"

func scanSchedule(row scanner) (domain.Schedule, error) {
	var v domain.Schedule
	err := row.Scan(&v.ID, &v.WorkspaceID, &v.DomainID, &v.Name, &v.URL, &v.Method, &v.IntervalSeconds, &v.Paused, &v.NextRunAt, &v.CreatedAt, &v.Version)
	return v, mapError(err)
}

func (s *Store) ListSchedules(ctx context.Context, ws string) ([]domain.Schedule, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+scheduleColumns+" FROM schedules WHERE workspace_id=$1 ORDER BY created_at,id LIMIT 20", ws)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	items := make([]domain.Schedule, 0)
	for rows.Next() {
		v, err := scanSchedule(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, v)
	}
	return items, rows.Err()
}

func (s *Store) GetSchedule(ctx context.Context, ws, id string) (domain.Schedule, error) {
	return scanSchedule(s.pool.QueryRow(ctx, "SELECT "+scheduleColumns+" FROM schedules WHERE workspace_id=$1 AND id=$2", ws, id))
}

func lockWorkspace(ctx context.Context, tx pgx.Tx, ws string) error {
	var id string
	return mapError(tx.QueryRow(ctx, "SELECT id FROM workspaces WHERE id=$1 FOR UPDATE", ws).Scan(&id))
}

func (s *Store) SaveSchedule(ctx context.Context, v domain.Schedule, create bool) (domain.Schedule, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return v, err
	}
	defer tx.Rollback(ctx)
	if err := lockWorkspace(ctx, tx, v.WorkspaceID); err != nil {
		return v, err
	}
	var verified bool
	if err := tx.QueryRow(ctx, "SELECT verified_at IS NOT NULL FROM verified_domains WHERE workspace_id=$1 AND id=$2", v.WorkspaceID, v.DomainID).Scan(&verified); err != nil {
		return v, mapError(err)
	}
	if !verified {
		return v, domain.Fail("VALIDATION", "Vérifiez le domaine avant de créer une tâche.")
	}
	if create {
		var count int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM schedules WHERE workspace_id=$1", v.WorkspaceID).Scan(&count); err != nil {
			return v, err
		}
		if count >= domain.MaxTasks {
			return v, domain.Fail("QUOTA_EXCEEDED", "Limite de 20 tâches par espace atteinte.")
		}
		if v.ID == "" {
			v.ID = domain.NewID()
		}
		v, err = scanSchedule(tx.QueryRow(ctx, "INSERT INTO schedules(id,workspace_id,domain_id,name,url,method,interval_seconds,paused,next_run_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING "+scheduleColumns, v.ID, v.WorkspaceID, v.DomainID, v.Name, v.URL, v.Method, v.IntervalSeconds, v.Paused, v.NextRunAt))
	} else {
		updated, updateErr := scanSchedule(tx.QueryRow(ctx, "UPDATE schedules SET domain_id=$3,name=$4,url=$5,method=$6,interval_seconds=$7,paused=$8,next_run_at=$9,version=version+1 WHERE workspace_id=$1 AND id=$2 AND version=$10 RETURNING "+scheduleColumns, v.WorkspaceID, v.ID, v.DomainID, v.Name, v.URL, v.Method, v.IntervalSeconds, v.Paused, v.NextRunAt, v.Version))
		if updateErr != nil {
			var fault *domain.Fault
			if errors.As(updateErr, &fault) && fault.Code == "NOT_FOUND" {
				var exists bool
				if lookupErr := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM schedules WHERE workspace_id=$1 AND id=$2)", v.WorkspaceID, v.ID).Scan(&exists); lookupErr != nil {
					return v, lookupErr
				}
				if exists {
					return v, domain.Fail("CONFLICT", "Cette tâche a changé pendant l’opération. Rechargez puis réessayez.")
				}
			}
			return v, updateErr
		}
		v = updated
	}
	if err != nil {
		return v, err
	}
	return v, mapError(tx.Commit(ctx))
}

func (s *Store) DeleteSchedule(ctx context.Context, ws, id string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := lockWorkspace(ctx, tx, ws); err != nil {
		return err
	}
	ct, err := tx.Exec(ctx, "DELETE FROM schedules WHERE workspace_id=$1 AND id=$2", ws, id)
	if err != nil {
		return mapError(err)
	}
	if ct.RowsAffected() == 0 {
		return domain.Fail("NOT_FOUND", "Tâche introuvable.")
	}
	return tx.Commit(ctx)
}

const executionColumns = "e.id,e.workspace_id,e.schedule_id,s.name,e.scheduled_for,e.status,e.attempt_count,e.claimed_until,COALESCE(e.claim_token::text,''),e.available_at,e.finished_at,e.final_http_status,e.duration_ms,e.last_error,e.trigger"

func scanExecution(row scanner) (domain.Execution, error) {
	var e domain.Execution
	err := row.Scan(&e.ID, &e.WorkspaceID, &e.ScheduleID, &e.ScheduleName, &e.ScheduledFor, &e.Status, &e.AttemptCount, &e.ClaimedUntil, &e.ClaimToken, &e.AvailableAt, &e.FinishedAt, &e.HTTPStatus, &e.DurationMS, &e.LastError, &e.Trigger)
	return e, mapError(err)
}

func hourlyCount(ctx context.Context, tx pgx.Tx, ws string, now time.Time) (int, error) {
	var n int
	// The caller holds the workspace lock. Pruning and admission therefore share
	// the same serialization boundary, even with concurrent schedulers and APIs.
	if _, err := tx.Exec(ctx, "DELETE FROM workspace_execution_events WHERE workspace_id=$1 AND created_at <= $2::timestamptz - interval '1 hour'", ws, now); err != nil {
		return 0, err
	}
	err := tx.QueryRow(ctx, "SELECT count(*) FROM workspace_execution_events WHERE workspace_id=$1 AND created_at > $2::timestamptz - interval '1 hour'", ws, now).Scan(&n)
	return n, err
}

func (s *Store) RunNow(ctx context.Context, ws, id string, now time.Time) (domain.Execution, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.Execution{}, err
	}
	defer tx.Rollback(ctx)
	if err := lockWorkspace(ctx, tx, ws); err != nil {
		return domain.Execution{}, err
	}
	v, err := scanSchedule(tx.QueryRow(ctx, "SELECT "+scheduleColumns+" FROM schedules WHERE workspace_id=$1 AND id=$2 FOR UPDATE", ws, id))
	if err != nil {
		return domain.Execution{}, err
	}
	if v.Paused {
		return domain.Execution{}, domain.Fail("CONFLICT", "Réactivez la tâche avant de l’exécuter.")
	}
	n, err := hourlyCount(ctx, tx, ws, now)
	if err != nil {
		return domain.Execution{}, err
	}
	if n >= domain.MaxExecutionsPerHour {
		return domain.Execution{}, domain.Fail("QUOTA_EXCEEDED", "Limite de 100 exécutions par heure atteinte.")
	}
	e := domain.Execution{ID: domain.NewID(), WorkspaceID: ws, ScheduleID: id, ScheduleName: v.Name, ScheduledFor: now, Status: "PENDING", AvailableAt: now, Trigger: "manual"}
	if _, err := tx.Exec(ctx, "INSERT INTO executions(id,workspace_id,schedule_id,scheduled_for,created_at,status,available_at,trigger) VALUES($1,$2,$3,$4,$4,'PENDING',$4,'manual')", e.ID, ws, id, now); err != nil {
		return domain.Execution{}, mapError(err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO workspace_execution_events(id,workspace_id,created_at) VALUES($1,$2,$3)", e.ID, ws, now); err != nil {
		return domain.Execution{}, mapError(err)
	}
	return e, mapError(tx.Commit(ctx))
}

func (s *Store) GetExecution(ctx context.Context, ws, id string) (domain.Execution, error) {
	return scanExecution(s.pool.QueryRow(ctx, "SELECT "+executionColumns+" FROM executions e JOIN schedules s ON s.workspace_id=e.workspace_id AND s.id=e.schedule_id WHERE e.workspace_id=$1 AND e.id=$2", ws, id))
}

func (s *Store) ListExecutions(ctx context.Context, ws, scheduleID, status string, page, pageSize int) ([]domain.Execution, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	where := " WHERE e.workspace_id=$1 AND ($2='' OR e.schedule_id::text=$2) AND ($3='' OR e.status=$3)"
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback(ctx)
	var total int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM executions e"+where, ws, scheduleID, status).Scan(&total); err != nil {
		return nil, 0, mapError(err)
	}
	rows, err := tx.Query(ctx, "SELECT "+executionColumns+" FROM executions e JOIN schedules s ON s.workspace_id=e.workspace_id AND s.id=e.schedule_id"+where+" ORDER BY e.scheduled_for DESC,e.id DESC LIMIT $4 OFFSET $5", ws, scheduleID, status, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, mapError(err)
	}
	items := make([]domain.Execution, 0)
	for rows.Next() {
		e, err := scanExecution(rows)
		if err != nil {
			rows.Close()
			return nil, 0, err
		}
		items = append(items, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, tx.Commit(ctx)
}

func (s *Store) ListAttempts(ctx context.Context, ws, id string) ([]domain.Attempt, error) {
	var exists bool
	if err := s.pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM executions WHERE workspace_id=$1 AND id=$2)", ws, id).Scan(&exists); err != nil {
		return nil, mapError(err)
	}
	if !exists {
		return nil, domain.Fail("NOT_FOUND", "Exécution introuvable.")
	}
	rows, err := s.pool.Query(ctx, "SELECT id,execution_id,attempt_no,sent_at,http_status,duration_ms,error_code FROM execution_attempts WHERE workspace_id=$1 AND execution_id=$2 ORDER BY attempt_no", ws, id)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	items := make([]domain.Attempt, 0)
	for rows.Next() {
		var a domain.Attempt
		if err := rows.Scan(&a.ID, &a.ExecutionID, &a.AttemptNo, &a.SentAt, &a.HTTPStatus, &a.DurationMS, &a.ErrorCode); err != nil {
			return nil, err
		}
		items = append(items, a)
	}
	return items, rows.Err()
}

func (s *Store) Overview(ctx context.Context, ws string, now time.Time) (domain.Overview, error) {
	var v domain.Overview
	if err := s.pool.QueryRow(ctx, "SELECT count(*),count(*) FILTER(WHERE NOT paused) FROM schedules WHERE workspace_id=$1", ws).Scan(&v.Schedules, &v.Active); err != nil {
		return v, mapError(err)
	}
	err := s.pool.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE status='SUCCEEDED'),count(*) FILTER(WHERE status='FAILED'),count(*) FILTER(WHERE status IN ('PENDING','RUNNING')),COALESCE(avg(duration_ms) FILTER(WHERE status IN ('SUCCEEDED','FAILED')),0) FROM executions WHERE workspace_id=$1 AND scheduled_for >= $2::timestamptz - interval '24 hours'`, ws, now).Scan(&v.Executions, &v.Succeeded, &v.Failed, &v.Pending, &v.AverageDurationMS)
	if err != nil {
		return v, mapError(err)
	}
	if v.Succeeded+v.Failed > 0 {
		v.SuccessRate = float64(v.Succeeded) * 100 / float64(v.Succeeded+v.Failed)
	}
	rows, err := s.pool.Query(ctx, `SELECT hour,count(e.id) FILTER(WHERE e.status='SUCCEEDED'),count(e.id) FILTER(WHERE e.status='FAILED') FROM generate_series(date_trunc('hour',$2::timestamptz)-interval '23 hours',date_trunc('hour',$2::timestamptz),interval '1 hour') AS hour LEFT JOIN executions e ON e.workspace_id=$1 AND e.scheduled_for>=hour AND e.scheduled_for<hour+interval '1 hour' GROUP BY hour ORDER BY hour`, ws, now)
	if err != nil {
		return v, mapError(err)
	}
	defer rows.Close()
	v.Hourly = make([]domain.Hour, 0, 24)
	for rows.Next() {
		var h domain.Hour
		if err := rows.Scan(&h.At, &h.Succeeded, &h.Failed); err != nil {
			return v, err
		}
		v.Hourly = append(v.Hourly, h)
	}
	return v, rows.Err()
}

// Tick serializes scheduler creation and user mutations on the workspace row.
// At most one occurrence per overdue schedule is created; missed intervals are
// coalesced and next_run_at advances to the next UTC boundary after now.
func (s *Store) Tick(ctx context.Context, now time.Time) (int, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, "SELECT w.id FROM workspaces w WHERE EXISTS(SELECT 1 FROM schedules s WHERE s.workspace_id=w.id AND NOT s.paused AND s.next_run_at<=$1) ORDER BY w.id LIMIT 100 FOR UPDATE OF w SKIP LOCKED", now)
	if err != nil {
		return 0, err
	}
	workspaces := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		workspaces = append(workspaces, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	created := 0
	for _, ws := range workspaces {
		n, err := hourlyCount(ctx, tx, ws, now)
		if err != nil {
			return 0, err
		}
		if n >= domain.MaxExecutionsPerHour {
			continue
		}
		rows, err := tx.Query(ctx, "SELECT "+scheduleColumns+" FROM schedules WHERE workspace_id=$1 AND NOT paused AND next_run_at<=$2 ORDER BY next_run_at,id FOR UPDATE", ws, now)
		if err != nil {
			return 0, err
		}
		due := make([]domain.Schedule, 0)
		for rows.Next() {
			v, err := scanSchedule(rows)
			if err != nil {
				rows.Close()
				return 0, err
			}
			due = append(due, v)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return 0, err
		}
		for _, v := range due {
			if n >= domain.MaxExecutionsPerHour {
				break
			}
			id := domain.NewID()
			ct, err := tx.Exec(ctx, "INSERT INTO executions(id,workspace_id,schedule_id,scheduled_for,created_at,status,available_at,trigger) VALUES($1,$2,$3,$4,$5,'PENDING',$5,'scheduled') ON CONFLICT(schedule_id,scheduled_for) DO NOTHING", id, ws, v.ID, v.NextRunAt, now)
			if err != nil {
				return 0, mapError(err)
			}
			if ct.RowsAffected() > 0 {
				if _, err := tx.Exec(ctx, "INSERT INTO workspace_execution_events(id,workspace_id,created_at) VALUES($1,$2,$3)", id, ws, now); err != nil {
					return 0, mapError(err)
				}
			}
			if _, err := tx.Exec(ctx, "UPDATE schedules SET next_run_at=$3,version=version+1 WHERE workspace_id=$1 AND id=$2", ws, v.ID, domain.NextRun(now, v.IntervalSeconds)); err != nil {
				return 0, err
			}
			created += int(ct.RowsAffected())
			n += int(ct.RowsAffected())
		}
	}
	return created, mapError(tx.Commit(ctx))
}

func (s *Store) Claim(ctx context.Context, now time.Time, lease time.Duration) (*domain.Claim, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	e, err := scanExecution(tx.QueryRow(ctx, "SELECT "+executionColumns+" FROM executions e JOIN schedules s ON s.workspace_id=e.workspace_id AND s.id=e.schedule_id WHERE (e.status='PENDING' AND e.available_at<=$1) OR (e.status='RUNNING' AND e.claimed_until<=$1) ORDER BY e.available_at,e.id LIMIT 1 FOR UPDATE OF e SKIP LOCKED", now))
	if err != nil {
		var f *domain.Fault
		if errors.As(err, &f) && f.Code == "NOT_FOUND" {
			return nil, nil
		}
		return nil, err
	}
	v, err := scanSchedule(tx.QueryRow(ctx, "SELECT "+scheduleColumns+" FROM schedules WHERE workspace_id=$1 AND id=$2", e.WorkspaceID, e.ScheduleID))
	if err != nil {
		return nil, err
	}
	until := now.Add(lease)
	e.ClaimToken = domain.NewID()
	e.ClaimedUntil = &until
	e.Status = "RUNNING"
	if _, err := tx.Exec(ctx, "UPDATE executions SET status='RUNNING',claimed_until=$2,claim_token=$3 WHERE id=$1", e.ID, until, e.ClaimToken); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &domain.Claim{Execution: e, Schedule: v}, nil
}

func (s *Store) Complete(ctx context.Context, claim domain.Claim, result domain.Result, now time.Time) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var count int
	err = tx.QueryRow(ctx, "SELECT attempt_count FROM executions WHERE workspace_id=$1 AND id=$2 AND status='RUNNING' AND claim_token=$3 AND claimed_until>$4 FOR UPDATE", claim.Execution.WorkspaceID, claim.Execution.ID, claim.Execution.ClaimToken, now).Scan(&count)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Fail("CONFLICT", "Le lease a expiré ou cette exécution a déjà été reprise.")
	}
	if err != nil {
		return mapError(err)
	}
	count++
	if result.DurationMS < 0 {
		result.DurationMS = 0
	}
	errorCode := result.ErrorCode
	if errorCode == "" && !domain.Successful(result) {
		errorCode = fmt.Sprintf("HTTP_%d", result.HTTPStatus)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO execution_attempts(id,workspace_id,execution_id,attempt_no,sent_at,http_status,duration_ms,error_code) VALUES($1,$2,$3,$4,$5,$6,$7,$8)", domain.NewID(), claim.Execution.WorkspaceID, claim.Execution.ID, count, now.Add(-time.Duration(result.DurationMS)*time.Millisecond), result.HTTPStatus, result.DurationMS, errorCode); err != nil {
		return mapError(err)
	}
	status := "FAILED"
	var finished *time.Time = &now
	available := now
	if domain.Successful(result) {
		status = "SUCCEEDED"
		errorCode = ""
	} else if count < domain.MaxAttempts && domain.Retryable(result) {
		status = "PENDING"
		finished = nil
		available = now.Add(domain.RetryDelay(count))
	}
	_, err = tx.Exec(ctx, "UPDATE executions SET status=$3,attempt_count=$4,claimed_until=NULL,claim_token=NULL,available_at=$5,finished_at=$6,final_http_status=$7,duration_ms=$8,last_error=$9 WHERE workspace_id=$1 AND id=$2", claim.Execution.WorkspaceID, claim.Execution.ID, status, count, available, finished, result.HTTPStatus, result.DurationMS, errorCode)
	if err != nil {
		return mapError(err)
	}
	return mapError(tx.Commit(ctx))
}
