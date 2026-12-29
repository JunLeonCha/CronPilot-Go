package domain

import "time"

type User struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	WorkspaceID   string `json:"workspaceId"`
	WorkspaceName string `json:"workspaceName"`
	Role          string `json:"role"`
}

type Domain struct {
	ID          string     `json:"id"`
	WorkspaceID string     `json:"-"`
	Hostname    string     `json:"hostname"`
	Token       string     `json:"token"`
	VerifiedAt  *time.Time `json:"verifiedAt"`
	CreatedAt   time.Time  `json:"createdAt"`
}

type Schedule struct {
	Version         int       `json:"version"`
	ID              string    `json:"id"`
	WorkspaceID     string    `json:"-"`
	DomainID        string    `json:"domainId"`
	Name            string    `json:"name"`
	URL             string    `json:"url"`
	Method          string    `json:"method"`
	IntervalSeconds int       `json:"intervalSeconds"`
	Paused          bool      `json:"paused"`
	NextRunAt       time.Time `json:"nextRunAt"`
	CreatedAt       time.Time `json:"createdAt"`
}

type Execution struct {
	ID           string     `json:"id"`
	WorkspaceID  string     `json:"-"`
	ScheduleID   string     `json:"scheduleId"`
	ScheduleName string     `json:"scheduleName"`
	ScheduledFor time.Time  `json:"scheduledFor"`
	Status       string     `json:"status"`
	AttemptCount int        `json:"attemptCount"`
	ClaimedUntil *time.Time `json:"claimedUntil"`
	ClaimToken   string     `json:"-"`
	AvailableAt  time.Time  `json:"availableAt"`
	FinishedAt   *time.Time `json:"finishedAt"`
	HTTPStatus   int        `json:"httpStatus"`
	DurationMS   int64      `json:"durationMs"`
	LastError    string     `json:"lastError"`
	Trigger      string     `json:"trigger"`
}

type Attempt struct {
	ID          string    `json:"id"`
	ExecutionID string    `json:"executionId"`
	AttemptNo   int       `json:"attemptNo"`
	SentAt      time.Time `json:"sentAt"`
	HTTPStatus  int       `json:"httpStatus"`
	DurationMS  int64     `json:"durationMs"`
	ErrorCode   string    `json:"errorCode"`
}

type Claim struct {
	Execution Execution
	Schedule  Schedule
}
type Result struct {
	HTTPStatus int
	DurationMS int64
	ErrorCode  string
}
type Overview struct {
	Schedules         int     `json:"schedules"`
	Active            int     `json:"active"`
	Executions        int     `json:"executions"`
	Succeeded         int     `json:"succeeded"`
	Failed            int     `json:"failed"`
	Pending           int     `json:"pending"`
	SuccessRate       float64 `json:"successRate"`
	AverageDurationMS float64 `json:"averageDurationMs"`
	Hourly            []Hour  `json:"hourly"`
}
type Hour struct {
	At        time.Time `json:"at"`
	Succeeded int       `json:"succeeded"`
	Failed    int       `json:"failed"`
}
type Fault struct {
	Code    string
	Message string
}

func (e *Fault) Error() string        { return e.Message }
func Fail(code, message string) error { return &Fault{code, message} }
