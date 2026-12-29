package domain

import (
	"testing"
	"time"
)

func TestNextRunUTC(t *testing.T) {
	now := time.Date(2026, 11, 2, 14, 57, 12, 0, time.FixedZone("Paris", 3600))
	for _, tt := range []struct {
		interval int
		want     string
	}{{300, "2026-11-02T14:00:00Z"}, {900, "2026-11-02T14:00:00Z"}, {3600, "2026-11-02T14:00:00Z"}, {86400, "2026-11-03T00:00:00Z"}} {
		if got := NextRun(now, tt.interval).Format(time.RFC3339); got != tt.want {
			t.Errorf("%d: %s != %s", tt.interval, got, tt.want)
		}
	}
	boundary := time.Date(2026, 1, 1, 0, 5, 0, 0, time.UTC)
	if !NextRun(boundary, 300).Equal(boundary.Add(5 * time.Minute)) {
		t.Fatal("boundary must advance")
	}
}

func TestScheduleInvariants(t *testing.T) {
	now := time.Now()
	d := Domain{ID: "d", WorkspaceID: "w", Hostname: "example.com", VerifiedAt: &now}
	valid := Schedule{DomainID: "d", WorkspaceID: "w", Name: "Ping", Method: "GET", URL: "https://example.com/health", IntervalSeconds: 300}
	if err := ValidateSchedule(valid, d); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*Schedule){func(s *Schedule) { s.WorkspaceID = "foreign" }, func(s *Schedule) { s.URL = "https://sub.example.com" }, func(s *Schedule) { s.IntervalSeconds = 60 }, func(s *Schedule) { s.Method = "DELETE" }, func(s *Schedule) { s.Name = " " }} {
		s := valid
		change(&s)
		if ValidateSchedule(s, d) == nil {
			t.Fatalf("accepted invalid %+v", s)
		}
	}
	d.VerifiedAt = nil
	if ValidateSchedule(valid, d) == nil {
		t.Fatal("accepted unverified")
	}
}

func TestUnsafeURLs(t *testing.T) {
	for _, u := range []string{"http://example.com", "https://127.0.0.1", "https://[::1]", "https://example.com:8443", "https://user:password@example.com", "https://example.com/#x", "https://localhost", "https://foo.local", "https://example.com./", "https://foo.test"} {
		if _, e := ValidateURL(u); e == nil {
			t.Errorf("accepted %s", u)
		}
	}
}
func TestRetryPolicy(t *testing.T) {
	if RetryDelay(1) != 30*time.Second || RetryDelay(2) != 2*time.Minute || RetryDelay(3) != 0 {
		t.Fatal("backoff")
	}
	for _, c := range []int{408, 429, 500, 503} {
		if !Retryable(Result{HTTPStatus: c}) {
			t.Errorf("must retry %d", c)
		}
	}
	for _, c := range []int{200, 301, 400, 401, 404} {
		if Retryable(Result{HTTPStatus: c}) {
			t.Errorf("must not retry %d", c)
		}
	}
	if Retryable(Result{ErrorCode: "SSRF_BLOCKED"}) || Retryable(Result{ErrorCode: "REDIRECT_BLOCKED"}) {
		t.Fatal("unsafe destinations never retry")
	}
}
