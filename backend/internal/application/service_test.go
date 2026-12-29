package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"cronpilot/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

// Embedding the port keeps each test explicit about the persistence interactions it exercises.
type testStore struct {
	Store
	user                                      domain.User
	domain                                    domain.Domain
	schedule                                  domain.Schedule
	claim                                     *domain.Claim
	saved                                     domain.Schedule
	hash, sessionHash, sessionUser, workspace string
	completeResult                            domain.Result
	completed, ran                            bool
	credentialErr                             error
	domainErr                                 error
}

func (f *testStore) Register(_ context.Context, email, hash, workspace string) (domain.User, error) {
	f.hash = hash
	f.workspace = workspace
	return f.user, nil
}
func (f *testStore) Credentials(_ context.Context, email string) (domain.User, string, error) {
	return f.user, f.hash, f.credentialErr
}
func (f *testStore) CreateSession(_ context.Context, user, hash string, _ time.Time) error {
	f.sessionUser = user
	f.sessionHash = hash
	return nil
}
func (f *testStore) Session(_ context.Context, hash string) (domain.User, error) {
	f.sessionHash = hash
	return f.user, nil
}
func (f *testStore) ListSchedules(_ context.Context, workspace string) ([]domain.Schedule, error) {
	f.workspace = workspace
	return []domain.Schedule{f.schedule}, nil
}
func (f *testStore) GetSchedule(_ context.Context, workspace, id string) (domain.Schedule, error) {
	f.workspace = workspace
	if f.schedule.ID != id {
		return domain.Schedule{}, domain.Fail("NOT_FOUND", "absent")
	}
	return f.schedule, nil
}
func (f *testStore) GetDomain(_ context.Context, workspace, id string) (domain.Domain, error) {
	f.workspace = workspace
	if f.domainErr != nil {
		return domain.Domain{}, f.domainErr
	}
	if f.domain.ID != id {
		return domain.Domain{}, domain.Fail("NOT_FOUND", "absent")
	}
	return f.domain, nil
}
func (f *testStore) SaveSchedule(_ context.Context, v domain.Schedule, _ bool) (domain.Schedule, error) {
	f.saved = v
	return v, nil
}
func (f *testStore) RunNow(_ context.Context, workspace, id string, now time.Time) (domain.Execution, error) {
	f.ran = true
	return domain.Execution{ID: "execution", ScheduleID: id, ScheduledFor: now}, nil
}
func (f *testStore) Claim(context.Context, time.Time, time.Duration) (*domain.Claim, error) {
	return f.claim, nil
}
func (f *testStore) Complete(_ context.Context, _ domain.Claim, result domain.Result, _ time.Time) error {
	f.completed = true
	f.completeResult = result
	return nil
}

type testSender struct {
	result domain.Result
	sent   bool
	key    string
	cancel context.CancelFunc
}

func (f *testSender) Send(_ context.Context, _ domain.Schedule, key string) domain.Result {
	f.sent = true
	f.key = key
	if f.cancel != nil {
		f.cancel()
	}
	return f.result
}

func fixture() (*Service, *testStore, domain.User) {
	now := time.Date(2026, 11, 2, 12, 1, 0, 0, time.UTC)
	u := domain.User{ID: "user", WorkspaceID: "workspace", Role: "admin"}
	d := domain.Domain{ID: "domain", WorkspaceID: u.WorkspaceID, Hostname: "public.example.com", VerifiedAt: &now}
	v := domain.Schedule{ID: "schedule", WorkspaceID: u.WorkspaceID, DomainID: d.ID, Name: "Health check", URL: "https://public.example.com/health", Method: "GET", IntervalSeconds: 300, NextRunAt: now.Add(time.Minute), CreatedAt: now.Add(-time.Hour)}
	f := &testStore{user: u, domain: d, schedule: v}
	s := New(f, nil, nil, false)
	s.Now = func() time.Time { return now }
	return s, f, u
}

func faultCode(t *testing.T, err error, want string) {
	t.Helper()
	var f *domain.Fault
	if !errors.As(err, &f) || f.Code != want {
		t.Fatalf("got %v, want fault %s", err, want)
	}
}

func TestRegistrationHashesPasswordAndSession(t *testing.T) {
	s, f, _ := fixture()
	password := "Strong-password-2026"
	u, token, err := s.Register(context.Background(), "  USER@Example.com ", password, "  My workspace  ")
	if err != nil {
		t.Fatal(err)
	}
	if f.hash == password || bcrypt.CompareHashAndPassword([]byte(f.hash), []byte(password)) != nil {
		t.Fatal("password not hashed")
	}
	if len(token) != 64 || f.sessionHash == token || f.sessionHash != tokenHash(token) || f.sessionUser != u.ID {
		t.Fatal("session token must be random and hashed at persistence boundary")
	}
	if f.workspace != "My workspace" {
		t.Fatal("workspace must be normalized")
	}
}
func TestRegistrationValidation(t *testing.T) {
	s, _, _ := fixture()
	for _, tc := range []struct{ email, password, name string }{{"broken", "Strong-password-2026", "Space"}, {"u@example.com", "short", "Space"}, {"u@example.com", strings.Repeat("é", 40), "Space"}, {"u@example.com", "Strong-password-2026", " "}} {
		_, _, err := s.Register(context.Background(), tc.email, tc.password, tc.name)
		faultCode(t, err, "VALIDATION")
	}
}
func TestLoginReturnsSamePublicErrorForUnknownOrWrongPassword(t *testing.T) {
	s, f, _ := fixture()
	f.hash = string(mustHash(t, "known-password-2026"))
	_, _, err := s.Login(context.Background(), "u@example.com", "wrong")
	faultCode(t, err, "UNAUTHORIZED")
	f.credentialErr = domain.Fail("NOT_FOUND", "database detail")
	_, _, err = s.Login(context.Background(), "u@example.com", "wrong")
	faultCode(t, err, "UNAUTHORIZED")
	if strings.Contains(err.Error(), "database") {
		t.Fatal("leaked credential lookup detail")
	}
}
func TestLoginDoesNotMaskDatabaseFailure(t *testing.T) {
	s, f, _ := fixture()
	f.credentialErr = errors.New("offline")
	_, _, err := s.Login(context.Background(), "u@example.com", "wrong")
	if err != f.credentialErr {
		t.Fatalf("got %v", err)
	}
}

func TestDemoAccountAndOldSessionAreDisabledOutsideDemoMode(t *testing.T) {
	s, f, _ := fixture()
	f.user.Email = "demo@cronpilot.local"
	f.hash = string(mustHash(t, "CronPilot-Demo-2026!"))
	_, _, err := s.Login(context.Background(), f.user.Email, "CronPilot-Demo-2026!")
	faultCode(t, err, "UNAUTHORIZED")
	_, err = s.Authenticate(context.Background(), strings.Repeat("a", 64))
	faultCode(t, err, "UNAUTHORIZED")
	s.Mode = true
	if _, _, err = s.Login(context.Background(), f.user.Email, "CronPilot-Demo-2026!"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Authenticate(context.Background(), strings.Repeat("a", 64)); err != nil {
		t.Fatal(err)
	}
}

func TestDemoEmailIsReservedAtRegistration(t *testing.T) {
	s, _, _ := fixture()
	_, _, err := s.Register(context.Background(), "demo@cronpilot.local", "strong-password-2026", "Space")
	faultCode(t, err, "VALIDATION")
}
func mustHash(t *testing.T, password string) []byte {
	t.Helper()
	v, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
func TestAuthenticateRejectsMalformedTokenBeforeStore(t *testing.T) {
	s, _, _ := fixture()
	for _, token := range []string{"", strings.Repeat("z", 64), strings.Repeat("a", 63)} {
		_, err := s.Authenticate(context.Background(), token)
		faultCode(t, err, "UNAUTHORIZED")
	}
}
func TestMembersAreAlwaysScopedAndRolesAreEnforced(t *testing.T) {
	s, f, u := fixture()
	if _, err := s.Schedules(context.Background(), u); err != nil || f.workspace != u.WorkspaceID {
		t.Fatal("tenant missing")
	}
	u.Role = "developer"
	_, err := s.Challenge(context.Background(), u, "public.example.com")
	faultCode(t, err, "FORBIDDEN")
	err = s.DeleteSchedule(context.Background(), u, "schedule")
	faultCode(t, err, "FORBIDDEN")
	u.WorkspaceID = ""
	_, err = s.Schedules(context.Background(), u)
	faultCode(t, err, "UNAUTHORIZED")
}
func TestScheduleCannotUseAnotherWorkspaceDomain(t *testing.T) {
	s, f, u := fixture()
	f.domain.WorkspaceID = "another"
	_, err := s.CreateSchedule(context.Background(), u, ScheduleInput{DomainID: "domain", Name: "Task", URL: "https://public.example.com", Method: "GET", IntervalSeconds: 300})
	faultCode(t, err, "VALIDATION")
	if f.saved.ID != "" {
		t.Fatal("invalid schedule persisted")
	}
}
func TestUnpauseReschedulesFromCurrentUTCSlot(t *testing.T) {
	s, f, u := fixture()
	f.schedule.Paused = true
	f.schedule.NextRunAt = s.Now().Add(-24 * time.Hour)
	paused := false
	v, err := s.UpdateSchedule(context.Background(), u, "schedule", SchedulePatch{Paused: &paused})
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 11, 2, 12, 5, 0, 0, time.UTC)
	if v.Paused || !v.NextRunAt.Equal(want) {
		t.Fatalf("got %+v", v)
	}
}
func TestPausedScheduleCannotRunManually(t *testing.T) {
	s, f, u := fixture()
	f.schedule.Paused = true
	_, err := s.RunNow(context.Background(), u, "schedule")
	faultCode(t, err, "CONFLICT")
	if f.ran {
		t.Fatal("paused schedule enqueued")
	}
}
func TestExecutionFiltersAreValidatedBeforePersistence(t *testing.T) {
	s, _, u := fixture()
	for _, tc := range []struct {
		status     string
		page, size int
	}{{"BOGUS", 1, 20}, {"", 0, 20}, {"", 1, 101}, {"", 1000001, 20}} {
		_, _, err := s.Executions(context.Background(), u, "", tc.status, tc.page, tc.size)
		faultCode(t, err, "VALIDATION")
	}
}
func TestWorkerUsesOccurrenceKeyAndAcknowledgesOutcome(t *testing.T) {
	s, f, _ := fixture()
	f.claim = &domain.Claim{Execution: domain.Execution{ID: "stable-occurrence"}, Schedule: f.schedule}
	sender := &testSender{result: domain.Result{HTTPStatus: 503, DurationMS: 12}}
	s.sender = sender
	worked, err := s.WorkOnce(context.Background())
	if err != nil || !worked || !sender.sent || sender.key != "stable-occurrence" || !f.completed || f.completeResult.HTTPStatus != 503 {
		t.Fatalf("worker outcome: worked=%v err=%v sender=%+v store=%+v", worked, err, sender, f)
	}
}
func TestWorkerDoesNotSendToUnverifiedDomain(t *testing.T) {
	s, f, _ := fixture()
	f.domain.VerifiedAt = nil
	f.claim = &domain.Claim{Execution: domain.Execution{ID: "occurrence"}, Schedule: f.schedule}
	sender := &testSender{}
	s.sender = sender
	_, err := s.WorkOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if sender.sent || !f.completed || f.completeResult.ErrorCode != "DESTINATION_NOT_VERIFIED" {
		t.Fatal("unverified target sent")
	}
}
func TestWorkerCancellationLeavesLeaseUnacknowledged(t *testing.T) {
	s, f, _ := fixture()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f.claim = &domain.Claim{Execution: domain.Execution{ID: "occurrence"}, Schedule: f.schedule}
	s.sender = &testSender{result: domain.Result{HTTPStatus: 200}, cancel: cancel}
	worked, err := s.WorkOnce(ctx)
	if !worked || !errors.Is(err, context.Canceled) || f.completed {
		t.Fatal("cancelled worker must leave recovery to lease expiration")
	}
}

func TestWorkerDatabaseFailureLeavesLeaseUnacknowledged(t *testing.T) {
	s, f, _ := fixture()
	f.claim = &domain.Claim{Execution: domain.Execution{ID: "occurrence"}, Schedule: f.schedule}
	f.domainErr = errors.New("database offline")
	sender := &testSender{}
	s.sender = sender
	worked, err := s.WorkOnce(context.Background())
	if !worked || err != f.domainErr || sender.sent || f.completed {
		t.Fatal("database error must leave occurrence recoverable")
	}
}

func TestWorkerMissingDomainFinishesWithoutOutboundRequest(t *testing.T) {
	s, f, _ := fixture()
	f.claim = &domain.Claim{Execution: domain.Execution{ID: "occurrence"}, Schedule: f.schedule}
	f.domainErr = domain.Fail("NOT_FOUND", "absent")
	sender := &testSender{}
	s.sender = sender
	worked, err := s.WorkOnce(context.Background())
	if !worked || err != nil || sender.sent || !f.completed || f.completeResult.ErrorCode != "DESTINATION_NOT_VERIFIED" {
		t.Fatal("missing destination must fail the occurrence without network I/O")
	}
}
