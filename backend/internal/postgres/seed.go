package postgres

import (
	"context"
	"fmt"
	"time"

	"cronpilot/internal/domain"
)

// SeedDemo is opt-in at composition time. Every record and hostname is synthetic;
// production startup never calls this method. Existing accounts are never reset.
func (s *Store) SeedDemo(ctx context.Context, passwordHash string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(730148212)"); err != nil {
		return err
	}
	var exists bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM users WHERE email='demo@cronpilot.local')").Scan(&exists); err != nil {
		return err
	}
	if exists {
		return tx.Commit(ctx)
	}
	uid, ws, did := domain.NewID(), domain.NewID(), domain.NewID()
	now := time.Now().UTC().Truncate(time.Second)
	if _, err := tx.Exec(ctx, "INSERT INTO users(id,email,password_hash) VALUES($1,'demo@cronpilot.local',$2)", uid, passwordHash); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO workspaces(id,name) VALUES($1,'Atelier Studio')", ws); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO workspace_members(workspace_id,user_id,role) VALUES($1,$2,'admin')", ws, uid); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO verified_domains(id,workspace_id,hostname,token,verified_at,created_at) VALUES($1,$2,'demo.cronpilot.test','synthetic-demo-challenge',$3,$3)", did, ws, now.Add(-48*time.Hour)); err != nil {
		return err
	}
	jobs := []domain.Schedule{
		{ID: domain.NewID(), Name: "Contrôler l’API", URL: "https://demo.cronpilot.test/health", Method: "GET", IntervalSeconds: 300},
		{ID: domain.NewID(), Name: "Synchroniser le catalogue", URL: "https://demo.cronpilot.test/sync", Method: "POST", IntervalSeconds: 900},
		{ID: domain.NewID(), Name: "Rafraîchir le cache", URL: "https://demo.cronpilot.test/refresh", Method: "POST", IntervalSeconds: 3600},
		{ID: domain.NewID(), Name: "Rapport quotidien", URL: "https://demo.cronpilot.test/report", Method: "GET", IntervalSeconds: 86400, Paused: true},
	}
	sequence := 0
	for j, job := range jobs {
		if _, err := tx.Exec(ctx, "INSERT INTO schedules(id,workspace_id,domain_id,name,url,method,interval_seconds,paused,next_run_at,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)", job.ID, ws, did, job.Name, job.URL, job.Method, job.IntervalSeconds, job.Paused, domain.NextRun(now, job.IntervalSeconds), now.Add(-48*time.Hour).Add(time.Duration(j)*time.Minute)); err != nil {
			return err
		}
		step := time.Duration(job.IntervalSeconds) * time.Second
		for at := now.Add(-24 * time.Hour).Truncate(step).Add(step); !at.After(now); at = at.Add(step) {
			sequence++
			status, httpStatus, count, errorCode := "SUCCEEDED", 200, 1, ""
			if sequence%43 == 0 {
				status = "FAILED"
				httpStatus = 503
				count = 3
				errorCode = "HTTP_503"
			} else if sequence%29 == 0 {
				count = 2
			}
			duration := int64(80 + (sequence*37)%580)
			id := domain.NewID()
			finished := at.Add(time.Duration(duration) * time.Millisecond)
			if count > 1 {
				finished = finished.Add(30 * time.Second)
			}
			if count == 3 {
				finished = finished.Add(2 * time.Minute)
			}
			if _, err := tx.Exec(ctx, "INSERT INTO executions(id,workspace_id,schedule_id,scheduled_for,created_at,status,attempt_count,available_at,finished_at,final_http_status,duration_ms,last_error,trigger) VALUES($1,$2,$3,$4,$4,$5,$6,$4,$7,$8,$9,$10,'scheduled')", id, ws, job.ID, at, status, count, finished, httpStatus, duration, errorCode); err != nil {
				return fmt.Errorf("seed execution: %w", err)
			}
			if at.After(now.Add(-time.Hour)) {
				if _, err := tx.Exec(ctx, "INSERT INTO workspace_execution_events(id,workspace_id,created_at) VALUES($1,$2,$3)", id, ws, at); err != nil {
					return fmt.Errorf("seed usage: %w", err)
				}
			}
			for attempt := 1; attempt <= count; attempt++ {
				attemptHTTP, attemptError := httpStatus, errorCode
				if attempt < count {
					attemptHTTP = 503
					attemptError = "HTTP_503"
				}
				sentAt := at
				if attempt >= 2 {
					sentAt = sentAt.Add(30 * time.Second)
				}
				if attempt == 3 {
					sentAt = sentAt.Add(2 * time.Minute)
				}
				if _, err := tx.Exec(ctx, "INSERT INTO execution_attempts(id,workspace_id,execution_id,attempt_no,sent_at,http_status,duration_ms,error_code) VALUES($1,$2,$3,$4,$5,$6,$7,$8)", domain.NewID(), ws, id, attempt, sentAt, attemptHTTP, duration, attemptError); err != nil {
					return fmt.Errorf("seed attempt: %w", err)
				}
			}
		}
	}
	return tx.Commit(ctx)
}
