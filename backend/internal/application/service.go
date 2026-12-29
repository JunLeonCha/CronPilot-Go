package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"cronpilot/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

// Service coordinates use cases. Persistence and outbound network are injected ports.
type Service struct {
	store    Store
	sender   Sender
	verifier Verifier
	Mode     bool
	Now      func() time.Time
}

func New(store Store, sender Sender, verifier Verifier, demo bool) *Service {
	return &Service{store: store, sender: sender, verifier: verifier, Mode: demo, Now: func() time.Time { return time.Now().UTC() }}
}

func (s *Service) Ready(ctx context.Context) error { return s.store.Ready(ctx) }

func requireMember(u domain.User) error {
	if u.ID == "" || u.WorkspaceID == "" {
		return domain.Fail("UNAUTHORIZED", "Connexion requise.")
	}
	if u.Role != "admin" && u.Role != "developer" {
		return domain.Fail("FORBIDDEN", "Accès à cet espace refusé.")
	}
	return nil
}

func requireAdmin(u domain.User) error {
	if err := requireMember(u); err != nil {
		return err
	}
	if u.Role != "admin" {
		return domain.Fail("FORBIDDEN", "Cette action nécessite le rôle administrateur.")
	}
	return nil
}

func normalizeEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	a, err := mail.ParseAddress(email)
	if err != nil || a.Address != email || len(email) > 254 || !strings.Contains(email, "@") {
		return "", domain.Fail("VALIDATION", "email : adresse e-mail invalide.")
	}
	return email, nil
}

func (s *Service) Register(ctx context.Context, email, password, workspace string) (domain.User, string, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return domain.User{}, "", err
	}
	if email == "demo@cronpilot.local" {
		return domain.User{}, "", domain.Fail("VALIDATION", "email : cette adresse est réservée au compte de démonstration.")
	}
	if len(password) < 12 || len(password) > 72 {
		return domain.User{}, "", domain.Fail("VALIDATION", "password : utilisez entre 12 et 72 octets.")
	}
	workspace = strings.TrimSpace(workspace)
	if utf8.RuneCountInString(workspace) < 2 || utf8.RuneCountInString(workspace) > 80 {
		return domain.User{}, "", domain.Fail("VALIDATION", "workspaceName : utilisez entre 2 et 80 caractères.")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return domain.User{}, "", err
	}
	u, err := s.store.Register(ctx, email, string(hash), workspace)
	if err != nil {
		return domain.User{}, "", err
	}
	token, err := s.newSession(ctx, u.ID)
	return u, token, err
}

// A valid dummy hash makes unknown-email and wrong-password paths do the same expensive work.
const dummyHash = "$2a$10$R9h/cIPz0gi.URNNX3kh2OPST9/PgBkqquzi.Ss7KIUgO2t0jWMUW"

func (s *Service) Login(ctx context.Context, email, password string) (domain.User, string, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return domain.User{}, "", domain.Fail("UNAUTHORIZED", "E-mail ou mot de passe incorrect.")
	}
	u, hash, lookupErr := s.store.Credentials(ctx, email)
	if lookupErr != nil {
		var fault *domain.Fault
		if !errors.As(lookupErr, &fault) || (fault.Code != "NOT_FOUND" && fault.Code != "UNAUTHORIZED") {
			return domain.User{}, "", lookupErr
		}
		hash = dummyHash
	}
	err = bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	if lookupErr != nil || err != nil || (!s.Mode && u.Email == "demo@cronpilot.local") {
		return domain.User{}, "", domain.Fail("UNAUTHORIZED", "E-mail ou mot de passe incorrect.")
	}
	token, err := s.newSession(ctx, u.ID)
	return u, token, err
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *Service) newSession(ctx context.Context, userID string) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := hex.EncodeToString(b)
	if err := s.store.CreateSession(ctx, userID, tokenHash(token), s.Now().Add(24*time.Hour)); err != nil {
		return "", err
	}
	return token, nil
}

func (s *Service) Authenticate(ctx context.Context, token string) (domain.User, error) {
	if len(token) != 64 {
		return domain.User{}, domain.Fail("UNAUTHORIZED", "Connexion requise.")
	}
	if _, err := hex.DecodeString(token); err != nil {
		return domain.User{}, domain.Fail("UNAUTHORIZED", "Connexion requise.")
	}
	u, err := s.store.Session(ctx, tokenHash(token))
	if err != nil {
		return domain.User{}, err
	}
	if !s.Mode && u.Email == "demo@cronpilot.local" {
		return domain.User{}, domain.Fail("UNAUTHORIZED", "Le compte de démonstration est désactivé.")
	}
	if err = requireMember(u); err != nil {
		return domain.User{}, err
	}
	return u, nil
}

func (s *Service) Logout(ctx context.Context, token string) error {
	if len(token) != 64 {
		return nil
	}
	return s.store.DeleteSession(ctx, tokenHash(token))
}

func (s *Service) Domains(ctx context.Context, u domain.User) ([]domain.Domain, error) {
	if err := requireMember(u); err != nil {
		return nil, err
	}
	return s.store.ListDomains(ctx, u.WorkspaceID)
}

func (s *Service) Challenge(ctx context.Context, u domain.User, host string) (domain.Domain, error) {
	if err := requireAdmin(u); err != nil {
		return domain.Domain{}, err
	}
	host = strings.ToLower(strings.TrimSpace(host))
	if err := domain.ValidateHostname(host); err != nil {
		return domain.Domain{}, err
	}
	if host == "demo.cronpilot.test" && !s.Mode {
		return domain.Domain{}, domain.Fail("VALIDATION", "hostname : domaine réservé au mode démonstration.")
	}
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return domain.Domain{}, err
	}
	d := domain.Domain{ID: domain.NewID(), WorkspaceID: u.WorkspaceID, Hostname: host, Token: hex.EncodeToString(tokenBytes), CreatedAt: s.Now()}
	return s.store.CreateDomain(ctx, d)
}

func (s *Service) Verify(ctx context.Context, u domain.User, id, method string) (domain.Domain, error) {
	if err := requireAdmin(u); err != nil {
		return domain.Domain{}, err
	}
	if method != "dns" && method != "https" {
		return domain.Domain{}, domain.Fail("VALIDATION", "method : choisissez dns ou https.")
	}
	d, err := s.store.GetDomain(ctx, u.WorkspaceID, id)
	if err != nil {
		return domain.Domain{}, err
	}
	if d.VerifiedAt != nil {
		return d, nil
	}
	if err = s.verifier.Verify(ctx, d, method); err != nil {
		return domain.Domain{}, err
	}
	now := s.Now()
	if err = s.store.VerifyDomain(ctx, u.WorkspaceID, id, now); err != nil {
		return domain.Domain{}, err
	}
	d.VerifiedAt = &now
	return d, nil
}

func (s *Service) Schedules(ctx context.Context, u domain.User) ([]domain.Schedule, error) {
	if err := requireMember(u); err != nil {
		return nil, err
	}
	return s.store.ListSchedules(ctx, u.WorkspaceID)
}

type ScheduleInput struct {
	DomainID        string `json:"domainId"`
	Name            string `json:"name"`
	URL             string `json:"url"`
	Method          string `json:"method"`
	IntervalSeconds int    `json:"intervalSeconds"`
	Paused          bool   `json:"paused"`
}

type SchedulePatch struct {
	DomainID        *string `json:"domainId"`
	Name            *string `json:"name"`
	URL             *string `json:"url"`
	Method          *string `json:"method"`
	IntervalSeconds *int    `json:"intervalSeconds"`
	Paused          *bool   `json:"paused"`
}

func (s *Service) CreateSchedule(ctx context.Context, u domain.User, in ScheduleInput) (domain.Schedule, error) {
	if err := requireMember(u); err != nil {
		return domain.Schedule{}, err
	}
	now := s.Now()
	v := domain.Schedule{ID: domain.NewID(), WorkspaceID: u.WorkspaceID, DomainID: in.DomainID, Name: strings.TrimSpace(in.Name), URL: strings.TrimSpace(in.URL), Method: in.Method, IntervalSeconds: in.IntervalSeconds, Paused: in.Paused, CreatedAt: now}
	d, err := s.store.GetDomain(ctx, u.WorkspaceID, v.DomainID)
	if err != nil {
		return domain.Schedule{}, err
	}
	if err = domain.ValidateSchedule(v, d); err != nil {
		return domain.Schedule{}, err
	}
	v.NextRunAt = domain.NextRun(now, v.IntervalSeconds)
	return s.store.SaveSchedule(ctx, v, true)
}

func (s *Service) UpdateSchedule(ctx context.Context, u domain.User, id string, in SchedulePatch) (domain.Schedule, error) {
	if err := requireMember(u); err != nil {
		return domain.Schedule{}, err
	}
	v, err := s.store.GetSchedule(ctx, u.WorkspaceID, id)
	if err != nil {
		return domain.Schedule{}, err
	}
	wasPaused, interval := v.Paused, v.IntervalSeconds
	if in.DomainID != nil {
		v.DomainID = *in.DomainID
	}
	if in.Name != nil {
		v.Name = strings.TrimSpace(*in.Name)
	}
	if in.URL != nil {
		v.URL = strings.TrimSpace(*in.URL)
	}
	if in.Method != nil {
		v.Method = *in.Method
	}
	if in.IntervalSeconds != nil {
		v.IntervalSeconds = *in.IntervalSeconds
	}
	if in.Paused != nil {
		v.Paused = *in.Paused
	}
	d, err := s.store.GetDomain(ctx, u.WorkspaceID, v.DomainID)
	if err != nil {
		return domain.Schedule{}, err
	}
	if err = domain.ValidateSchedule(v, d); err != nil {
		return domain.Schedule{}, err
	}
	if (wasPaused && !v.Paused) || interval != v.IntervalSeconds {
		v.NextRunAt = domain.NextRun(s.Now(), v.IntervalSeconds)
	}
	return s.store.SaveSchedule(ctx, v, false)
}

func (s *Service) DeleteSchedule(ctx context.Context, u domain.User, id string) error {
	if err := requireAdmin(u); err != nil {
		return err
	}
	return s.store.DeleteSchedule(ctx, u.WorkspaceID, id)
}

func (s *Service) RunNow(ctx context.Context, u domain.User, id string) (domain.Execution, error) {
	if err := requireMember(u); err != nil {
		return domain.Execution{}, err
	}
	v, err := s.store.GetSchedule(ctx, u.WorkspaceID, id)
	if err != nil {
		return domain.Execution{}, err
	}
	if v.Paused {
		return domain.Execution{}, domain.Fail("CONFLICT", "Réactivez la tâche avant de l’exécuter.")
	}
	return s.store.RunNow(ctx, u.WorkspaceID, id, s.Now())
}

func (s *Service) Executions(ctx context.Context, u domain.User, scheduleID, status string, page, size int) ([]domain.Execution, int, error) {
	if err := requireMember(u); err != nil {
		return nil, 0, err
	}
	if page < 1 || page > 1000000 || size < 1 || size > 100 {
		return nil, 0, domain.Fail("VALIDATION", "Pagination invalide : page ≥ 1, pageSize entre 1 et 100.")
	}
	if status != "" && status != "PENDING" && status != "RUNNING" && status != "SUCCEEDED" && status != "FAILED" {
		return nil, 0, domain.Fail("VALIDATION", "status : filtre inconnu.")
	}
	return s.store.ListExecutions(ctx, u.WorkspaceID, scheduleID, status, page, size)
}

func (s *Service) Attempts(ctx context.Context, u domain.User, executionID string) ([]domain.Attempt, error) {
	if err := requireMember(u); err != nil {
		return nil, err
	}
	return s.store.ListAttempts(ctx, u.WorkspaceID, executionID)
}

func (s *Service) Execution(ctx context.Context, u domain.User, executionID string) (domain.Execution, error) {
	if err := requireMember(u); err != nil {
		return domain.Execution{}, err
	}
	return s.store.GetExecution(ctx, u.WorkspaceID, executionID)
}

func (s *Service) Overview(ctx context.Context, u domain.User) (domain.Overview, error) {
	if err := requireMember(u); err != nil {
		return domain.Overview{}, err
	}
	return s.store.Overview(ctx, u.WorkspaceID, s.Now())
}

func (s *Service) Tick(ctx context.Context) (int, error) { return s.store.Tick(ctx, s.Now()) }

// WorkOnce claims a recoverable lease before network I/O; no database transaction spans the call.
func (s *Service) WorkOnce(ctx context.Context) (bool, error) {
	claim, err := s.store.Claim(ctx, s.Now(), 45*time.Second)
	if err != nil || claim == nil {
		return false, err
	}
	d, err := s.store.GetDomain(ctx, claim.Schedule.WorkspaceID, claim.Schedule.DomainID)
	if err != nil {
		var fault *domain.Fault
		if errors.As(err, &fault) && fault.Code == "NOT_FOUND" {
			return true, s.store.Complete(ctx, *claim, domain.Result{ErrorCode: "DESTINATION_NOT_VERIFIED"}, s.Now())
		}
		// An unavailable database must not turn a recoverable occurrence into a failed attempt.
		return true, err
	}
	var result domain.Result
	if d.VerifiedAt == nil || domain.ValidateSchedule(claim.Schedule, d) != nil {
		result.ErrorCode = "DESTINATION_NOT_VERIFIED"
	} else {
		result = s.sender.Send(ctx, claim.Schedule, claim.Execution.ID)
	}
	// A cancelled process must leave the lease to expire rather than falsely acknowledging success.
	if err = ctx.Err(); err != nil {
		return true, err
	}
	return true, s.store.Complete(ctx, *claim, result, s.Now())
}
