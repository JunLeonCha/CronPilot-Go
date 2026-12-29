package postgres

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"cronpilot/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Tests require an explicit disposable database URL. Each test creates and drops
// only its own randomly named schema, leaving other schemas and databases intact.
func testStore(t *testing.T) *Store {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL absent : intégration PostgreSQL non exécutée")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	schema := "cp_test_" + strings.ReplaceAll(domain.NewID(), "-", "")
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		admin.Close(ctx)
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	cfg.MaxConns = 12
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	s := &Store{pool: pool}
	t.Cleanup(func() {
		s.Close()
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error(err)
		}
		admin.Close(ctx)
	})
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	return s
}

func fixture(t *testing.T, s *Store) (domain.User, domain.Domain, domain.Schedule) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	u, err := s.Register(ctx, domain.NewID()+"@test.invalid", "hashed-test-password", "Workspace test")
	if err != nil {
		t.Fatal(err)
	}
	d, err := s.CreateDomain(ctx, domain.Domain{ID: domain.NewID(), WorkspaceID: u.WorkspaceID, Hostname: "api.example.com", Token: "test-token"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.VerifyDomain(ctx, u.WorkspaceID, d.ID, now); err != nil {
		t.Fatal(err)
	}
	d.VerifiedAt = &now
	v, err := s.SaveSchedule(ctx, domain.Schedule{ID: domain.NewID(), WorkspaceID: u.WorkspaceID, DomainID: d.ID, Name: "Test HTTP", URL: "https://api.example.com/health", Method: "GET", IntervalSeconds: 300, NextRunAt: now.Add(-time.Minute)}, true)
	if err != nil {
		t.Fatal(err)
	}
	return u, d, v
}

func assertFault(t *testing.T, err error, code string) {
	t.Helper()
	var f *domain.Fault
	if !errors.As(err, &f) || f.Code != code {
		t.Fatalf("wanted fault %s, got %v", code, err)
	}
}

func TestMigrationsAndTenantIsolation(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	if err := s.Migrate(ctx); err != nil {
		t.Fatalf("migration replay: %v", err)
	}
	a, d, v := fixture(t, s)
	b, err := s.Register(ctx, "other@test.invalid", "hash", "Other workspace")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.GetDomain(ctx, b.WorkspaceID, d.ID)
	assertFault(t, err, "NOT_FOUND")
	_, err = s.GetSchedule(ctx, b.WorkspaceID, v.ID)
	assertFault(t, err, "NOT_FOUND")
	cross := v
	cross.ID = domain.NewID()
	cross.WorkspaceID = b.WorkspaceID
	_, err = s.SaveSchedule(ctx, cross, true)
	assertFault(t, err, "NOT_FOUND")
	_, err = s.pool.Exec(ctx, "INSERT INTO schedules(id,workspace_id,domain_id,name,url,method,interval_seconds,next_run_at) VALUES($1,$2,$3,'cross-tenant','https://api.example.com/','GET',300,now())", domain.NewID(), b.WorkspaceID, d.ID)
	if err == nil {
		t.Fatal("composite foreign key accepted cross-tenant domain")
	}
	e, err := s.RunNow(ctx, a.WorkspaceID, v.ID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.GetExecution(ctx, a.WorkspaceID, e.ID)
	if err != nil || got.ID != e.ID {
		t.Fatalf("execution detail: %+v %v", got, err)
	}
	_, err = s.GetExecution(ctx, b.WorkspaceID, e.ID)
	assertFault(t, err, "NOT_FOUND")
	_, err = s.ListAttempts(ctx, b.WorkspaceID, e.ID)
	assertFault(t, err, "NOT_FOUND")
	items, total, err := s.ListExecutions(ctx, b.WorkspaceID, "", "", 1, 20)
	if err != nil || total != 0 || len(items) != 0 {
		t.Fatalf("leaked executions: %+v %d %v", items, total, err)
	}
	err = s.DeleteSchedule(ctx, b.WorkspaceID, v.ID)
	assertFault(t, err, "NOT_FOUND")
}

func TestConcurrentSchedulersCreateOneOccurrenceAndPause(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	u, _, v := fixture(t, s)
	now := time.Now().UTC().Truncate(time.Second)
	var created atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			n, err := s.Tick(ctx, now)
			if err != nil {
				t.Error(err)
			}
			created.Add(int64(n))
		}()
	}
	wg.Wait()
	if created.Load() != 1 {
		t.Fatalf("created %d, want one", created.Load())
	}
	items, total, err := s.ListExecutions(ctx, u.WorkspaceID, "", "", 1, 20)
	if err != nil || total != 1 || len(items) != 1 {
		t.Fatalf("history: %d %v", total, err)
	}
	updated, err := s.GetSchedule(ctx, u.WorkspaceID, v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !updated.NextRunAt.Equal(domain.NextRun(now, 300)) {
		t.Fatalf("next run: %v", updated.NextRunAt)
	}
	updated.Paused = true
	updated.NextRunAt = now.Add(-time.Minute)
	if _, err := s.SaveSchedule(ctx, updated, false); err != nil {
		t.Fatal(err)
	}
	if n, err := s.Tick(ctx, now.Add(time.Minute)); err != nil || n != 0 {
		t.Fatalf("paused tick: %d %v", n, err)
	}
	_, err = s.RunNow(ctx, u.WorkspaceID, v.ID, now.Add(time.Minute))
	assertFault(t, err, "CONFLICT")
}

func TestExpiredLeaseRecoveryAndFencing(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	u, _, v := fixture(t, s)
	now := time.Now().UTC().Truncate(time.Second)
	e, err := s.RunNow(ctx, u.WorkspaceID, v.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	first, err := s.Claim(ctx, now, 30*time.Second)
	if err != nil || first == nil {
		t.Fatalf("first claim %v", err)
	}
	if next, err := s.Claim(ctx, now.Add(5*time.Second), 30*time.Second); err != nil || next != nil {
		t.Fatalf("claimed active lease: %+v %v", next, err)
	}
	recovered, err := s.Claim(ctx, now.Add(31*time.Second), 30*time.Second)
	if err != nil || recovered == nil {
		t.Fatalf("recovery: %v", err)
	}
	if recovered.Execution.ID != e.ID || recovered.Execution.ClaimToken == first.Execution.ClaimToken {
		t.Fatal("recovery lost occurrence or did not fence old worker")
	}
	err = s.Complete(ctx, *first, domain.Result{HTTPStatus: 200, DurationMS: 12}, now.Add(32*time.Second))
	assertFault(t, err, "CONFLICT")
	if err := s.Complete(ctx, *recovered, domain.Result{HTTPStatus: 200, DurationMS: 12}, now.Add(32*time.Second)); err != nil {
		t.Fatal(err)
	}
	attempts, err := s.ListAttempts(ctx, u.WorkspaceID, e.ID)
	if err != nil || len(attempts) != 1 {
		t.Fatalf("attempts %+v %v", attempts, err)
	}
	items, _, err := s.ListExecutions(ctx, u.WorkspaceID, "", "", 1, 20)
	if err != nil || items[0].Status != "SUCCEEDED" || items[0].AttemptCount != 1 {
		t.Fatalf("completion: %+v %v", items, err)
	}
	err = s.Complete(ctx, *recovered, domain.Result{HTTPStatus: 200}, now.Add(33*time.Second))
	assertFault(t, err, "CONFLICT")
}

func TestRetriesAreBoundedAndKeepOccurrence(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	u, _, v := fixture(t, s)
	now := time.Now().UTC().Truncate(time.Second)
	e, err := s.RunNow(ctx, u.WorkspaceID, v.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	for n := 1; n <= 3; n++ {
		claim, err := s.Claim(ctx, now, 30*time.Second)
		if err != nil || claim == nil {
			t.Fatalf("claim %d: %v", n, err)
		}
		if claim.Execution.ID != e.ID {
			t.Fatal("retry created another occurrence")
		}
		finish := now.Add(time.Second)
		if err := s.Complete(ctx, *claim, domain.Result{HTTPStatus: 500, DurationMS: 33}, finish); err != nil {
			t.Fatal(err)
		}
		if n < 3 {
			available := finish.Add(domain.RetryDelay(n))
			if claim, err := s.Claim(ctx, available.Add(-time.Second), 30*time.Second); err != nil || claim != nil {
				t.Fatalf("early retry %d: %+v %v", n, claim, err)
			}
			now = available
		}
	}
	if claim, err := s.Claim(ctx, now.Add(time.Hour), 30*time.Second); err != nil || claim != nil {
		t.Fatalf("fourth attempt allowed: %+v %v", claim, err)
	}
	items, total, err := s.ListExecutions(ctx, u.WorkspaceID, v.ID, "FAILED", 1, 20)
	if err != nil || total != 1 || items[0].AttemptCount != 3 || items[0].HTTPStatus != 500 {
		t.Fatalf("failed history %+v %v", items, err)
	}
	attempts, err := s.ListAttempts(ctx, u.WorkspaceID, e.ID)
	if err != nil || len(attempts) != 3 {
		t.Fatalf("attempt count %d %v", len(attempts), err)
	}
	for i, a := range attempts {
		if a.AttemptNo != i+1 || a.ExecutionID != e.ID {
			t.Fatalf("attempt %+v", a)
		}
	}
}

func TestPermanentFailuresDoNotRetry(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	u, _, v := fixture(t, s)
	now := time.Now().UTC().Truncate(time.Second)
	for i, result := range []domain.Result{{HTTPStatus: 400}, {HTTPStatus: 302, ErrorCode: "REDIRECT_BLOCKED"}, {ErrorCode: "SSRF_BLOCKED"}} {
		at := now.Add(time.Duration(i) * time.Minute)
		if _, err := s.RunNow(ctx, u.WorkspaceID, v.ID, at); err != nil {
			t.Fatal(err)
		}
		c, err := s.Claim(ctx, at, 30*time.Second)
		if err != nil || c == nil {
			t.Fatalf("claim %v", err)
		}
		if err := s.Complete(ctx, *c, result, at.Add(time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	items, total, err := s.ListExecutions(ctx, u.WorkspaceID, "", "FAILED", 1, 20)
	if err != nil || total != 3 {
		t.Fatalf("failures %+v %v", items, err)
	}
	for _, e := range items {
		if e.AttemptCount != 1 {
			t.Fatalf("unexpected retry: %+v", e)
		}
	}
}

func TestConcurrentTaskQuota(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	u, _, base := fixture(t, s)
	for i := 1; i < 19; i++ {
		v := base
		v.ID = domain.NewID()
		if _, err := s.SaveSchedule(ctx, v, true); err != nil {
			t.Fatal(err)
		}
	}
	var successes atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v := base
			v.ID = domain.NewID()
			_, err := s.SaveSchedule(ctx, v, true)
			if err == nil {
				successes.Add(1)
			} else {
				var fault *domain.Fault
				if !errors.As(err, &fault) || fault.Code != "QUOTA_EXCEEDED" {
					t.Errorf("wanted quota failure, got %v", err)
				}
			}
		}()
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatalf("quota accepted %d, want1", successes.Load())
	}
	items, err := s.ListSchedules(ctx, u.WorkspaceID)
	if err != nil || len(items) != 20 {
		t.Fatalf("schedules %d %v", len(items), err)
	}
}

func TestConcurrentExecutionQuotaSharedWithScheduler(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	u, _, v := fixture(t, s)
	now := time.Now().UTC().Truncate(time.Second)
	for i := 0; i < 99; i++ {
		if _, err := s.RunNow(ctx, u.WorkspaceID, v.ID, now.Add(-time.Duration(i+1)*time.Millisecond)); err != nil {
			t.Fatal(err)
		}
	}
	var successes atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := s.RunNow(ctx, u.WorkspaceID, v.ID, now.Add(time.Duration(i)*time.Microsecond))
			if err == nil {
				successes.Add(1)
			} else {
				var fault *domain.Fault
				if !errors.As(err, &fault) || fault.Code != "QUOTA_EXCEEDED" {
					t.Errorf("wanted quota failure, got %v", err)
				}
			}
		}(i)
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatalf("quota accepted %d, want1", successes.Load())
	}
	if n, err := s.Tick(ctx, now.Add(time.Second)); err != nil || n != 0 {
		t.Fatalf("scheduler bypassed shared quota: %d %v", n, err)
	}
	if n, err := s.Tick(ctx, now.Add(time.Hour+time.Second)); err != nil || n != 1 {
		var count int
		_ = s.pool.QueryRow(ctx, "SELECT count(*) FROM executions WHERE workspace_id=$1 AND created_at > $2::timestamptz - interval '1 hour'", u.WorkspaceID, now.Add(time.Hour+time.Second)).Scan(&count)
		current, _ := s.GetSchedule(ctx, u.WorkspaceID, v.ID)
		t.Fatalf("quota did not recover: %d %v (hourly=%d next=%s now=%s)", n, err, count, current.NextRunAt, now.Add(time.Hour+time.Second))
	}
}

func TestSessionsAndDemoSeedAreIdempotent(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	if err := s.SeedDemo(ctx, "original-hash"); err != nil {
		t.Fatal(err)
	}
	if err := s.SeedDemo(ctx, "replacement-hash"); err != nil {
		t.Fatal(err)
	}
	u, hash, err := s.Credentials(ctx, "demo@cronpilot.local")
	if err != nil || hash != "original-hash" {
		t.Fatalf("seed reset password: %q %v", hash, err)
	}
	if err := s.CreateSession(ctx, u.ID, "hashed-session", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	got, err := s.Session(ctx, "hashed-session")
	if err != nil || got.ID != u.ID {
		t.Fatalf("session %+v %v", got, err)
	}
	if err := s.DeleteSession(ctx, "hashed-session"); err != nil {
		t.Fatal(err)
	}
	_, err = s.Session(ctx, "hashed-session")
	assertFault(t, err, "UNAUTHORIZED")
	if err := s.CreateSession(ctx, u.ID, "expired-session", time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	_, err = s.Session(ctx, "expired-session")
	assertFault(t, err, "UNAUTHORIZED")
	overview, err := s.Overview(ctx, u.WorkspaceID, time.Now().UTC())
	if err != nil || overview.Schedules != 4 || overview.Executions < 300 || len(overview.Hourly) != 24 {
		t.Fatalf("demo overview %+v %v", overview, err)
	}
}

func TestStaleUpdatesCannotUndoSchedulerOrOtherEdits(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	u, _, original := fixture(t, s)
	now := time.Now().UTC().Truncate(time.Second)
	if n, err := s.Tick(ctx, now); err != nil || n != 1 {
		t.Fatalf("tick: %d %v", n, err)
	}
	stale := original
	stale.Name = "Ancienne édition"
	_, err := s.SaveSchedule(ctx, stale, false)
	assertFault(t, err, "CONFLICT")
	fresh, err := s.GetSchedule(ctx, u.WorkspaceID, original.ID)
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Version <= original.Version || !fresh.NextRunAt.Equal(domain.NextRun(now, 300)) {
		t.Fatalf("scheduler advancement reverted: %+v", fresh)
	}
	first := fresh
	first.Name = "Nouvelle édition"
	updated, err := s.SaveSchedule(ctx, first, false)
	if err != nil {
		t.Fatal(err)
	}
	fresh.Paused = true
	_, err = s.SaveSchedule(ctx, fresh, false)
	assertFault(t, err, "CONFLICT")
	got, err := s.GetSchedule(ctx, u.WorkspaceID, original.ID)
	if err != nil || got.Name != updated.Name || got.Paused {
		t.Fatalf("stale edit changed data: %+v %v", got, err)
	}
}

func TestDeletingScheduleCannotResetExecutionQuota(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	u, _, v := fixture(t, s)
	now := time.Now().UTC().Truncate(time.Second)
	for i := 0; i < 100; i++ {
		if _, err := s.RunNow(ctx, u.WorkspaceID, v.ID, now.Add(-time.Duration(i+1)*time.Millisecond)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DeleteSchedule(ctx, u.WorkspaceID, v.ID); err != nil {
		t.Fatal(err)
	}
	v.ID = domain.NewID()
	replacement, err := s.SaveSchedule(ctx, v, true)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.RunNow(ctx, u.WorkspaceID, replacement.ID, now.Add(time.Second))
	assertFault(t, err, "QUOTA_EXCEEDED")
	if _, err := s.RunNow(ctx, u.WorkspaceID, replacement.ID, now.Add(time.Hour)); err != nil {
		t.Fatalf("expired ledger should release quota: %v", err)
	}
	var retained int
	if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM workspace_execution_events WHERE workspace_id=$1", u.WorkspaceID).Scan(&retained); err != nil || retained != 1 {
		t.Fatalf("ledger not pruned: %d %v", retained, err)
	}
}
