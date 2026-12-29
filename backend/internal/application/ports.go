package application

import (
	"context"
	"cronpilot/internal/domain"
	"time"
)

// Store is the transactional persistence boundary. Private methods always take a workspace.
type Store interface {
	Ready(context.Context) error
	Register(context.Context, string, string, string) (domain.User, error)
	Credentials(context.Context, string) (domain.User, string, error)
	CreateSession(context.Context, string, string, time.Time) error
	Session(context.Context, string) (domain.User, error)
	DeleteSession(context.Context, string) error
	ListDomains(context.Context, string) ([]domain.Domain, error)
	CreateDomain(context.Context, domain.Domain) (domain.Domain, error)
	GetDomain(context.Context, string, string) (domain.Domain, error)
	VerifyDomain(context.Context, string, string, time.Time) error
	ListSchedules(context.Context, string) ([]domain.Schedule, error)
	GetSchedule(context.Context, string, string) (domain.Schedule, error)
	SaveSchedule(context.Context, domain.Schedule, bool) (domain.Schedule, error)
	DeleteSchedule(context.Context, string, string) error
	RunNow(context.Context, string, string, time.Time) (domain.Execution, error)
	ListExecutions(context.Context, string, string, string, int, int) ([]domain.Execution, int, error)
	GetExecution(context.Context, string, string) (domain.Execution, error)
	ListAttempts(context.Context, string, string) ([]domain.Attempt, error)
	Overview(context.Context, string, time.Time) (domain.Overview, error)
	Tick(context.Context, time.Time) (int, error)
	Claim(context.Context, time.Time, time.Duration) (*domain.Claim, error)
	Complete(context.Context, domain.Claim, domain.Result, time.Time) error
	SeedDemo(context.Context, string) error
}

type Sender interface {
	Send(context.Context, domain.Schedule, string) domain.Result
}
type Verifier interface {
	Verify(context.Context, domain.Domain, string) error
}
