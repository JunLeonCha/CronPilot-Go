package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cronpilot/internal/application"
	"cronpilot/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

type fakeStore struct {
	application.Store
	readyErr, sessionErr, listErr error
	hash                          string
	user                          domain.User
	workspace, storedSession      string
}

func (f *fakeStore) Ready(context.Context) error { return f.readyErr }
func (f *fakeStore) Session(_ context.Context, _ string) (domain.User, error) {
	return f.user, f.sessionErr
}
func (f *fakeStore) Credentials(context.Context, string) (domain.User, string, error) {
	return f.user, f.hash, nil
}
func (f *fakeStore) CreateSession(_ context.Context, _ string, token string, _ time.Time) error {
	f.storedSession = token
	return nil
}
func (f *fakeStore) ListSchedules(_ context.Context, workspace string) ([]domain.Schedule, error) {
	f.workspace = workspace
	return nil, f.listErr
}

func (f *fakeStore) GetExecution(_ context.Context, workspace, id string) (domain.Execution, error) {
	f.workspace = workspace
	if id != "owned" {
		return domain.Execution{}, domain.Fail("NOT_FOUND", "Ressource introuvable.")
	}
	return domain.Execution{ID: id, WorkspaceID: workspace, Status: "SUCCEEDED"}, nil
}

func setup() (http.Handler, *fakeStore) {
	f := &fakeStore{user: domain.User{ID: "user", WorkspaceID: "workspace", Role: "admin"}}
	return New(application.New(f, nil, nil, true), "http://localhost:5173", false), f
}
func request(h http.Handler, method, path, body, origin string, authenticated bool) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	if authenticated {
		r.AddCookie(&http.Cookie{Name: cookieName, Value: strings.Repeat("a", 64)})
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func errorCode(t *testing.T, w *httptest.ResponseRecorder, want string) {
	t.Helper()
	var v struct {
		Error struct{ Code, Message, RequestID string }
	}
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	if v.Error.Code != want || v.Error.Message == "" || v.Error.RequestID == "" {
		t.Fatalf("invalid error %s", w.Body.String())
	}
}

func TestHealthDistinguishesLivenessAndReadiness(t *testing.T) {
	h, f := setup()
	f.readyErr = errors.New("database offline")
	if w := request(h, "GET", "/health/live", "", "", false); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w := request(h, "GET", "/health/ready", "", "", false); w.Code != 503 {
		t.Fatal(w.Code)
	}
}
func TestPrivateRoutesRequireSessionAndReturnRequestID(t *testing.T) {
	h, _ := setup()
	for _, path := range []string{"/api/v1/auth/me", "/api/v1/schedules", "/api/v1/domains", "/api/v1/executions", "/api/v1/docs"} {
		w := request(h, "GET", path, "", "", false)
		if w.Code != 401 {
			t.Fatalf("%s: %d", path, w.Code)
		}
		errorCode(t, w, "UNAUTHORIZED")
		if w.Header().Get("X-Request-ID") == "" {
			t.Fatal("missing request id")
		}
	}
}
func TestSchedulesAreTenantScopedAndEmptyListsAreArrays(t *testing.T) {
	h, f := setup()
	w := request(h, "GET", "/api/v1/schedules", "", "", true)
	if w.Code != 200 || w.Body.String() != "{\"items\":[]}\n" || f.workspace != "workspace" {
		t.Fatalf("%d %s scope=%s", w.Code, w.Body.String(), f.workspace)
	}
}

func TestExecutionDetailIsTenantScoped(t *testing.T) {
	h, f := setup()
	w := request(h, "GET", "/api/v1/executions/owned", "", "", true)
	if w.Code != 200 || f.workspace != "workspace" || !strings.Contains(w.Body.String(), `"status":"SUCCEEDED"`) {
		t.Fatalf("%d %s workspace=%s", w.Code, w.Body.String(), f.workspace)
	}
	w = request(h, "GET", "/api/v1/executions/foreign", "", "", true)
	if w.Code != 404 {
		t.Fatal(w.Code)
	}
	errorCode(t, w, "NOT_FOUND")
}
func TestCrossOriginMutationsAreRefused(t *testing.T) {
	h, _ := setup()
	for _, origin := range []string{"https://evil.example", "null", "http://localhost:5173.evil.example"} {
		w := request(h, "POST", "/api/v1/auth/login", `{"email":"u@example.com","password":"password"}`, origin, false)
		if w.Code != 403 {
			t.Fatalf("origin %s status %d", origin, w.Code)
		}
		errorCode(t, w, "FORBIDDEN")
	}
}
func TestCrossSiteFetchIsRefusedEvenWithoutOrigin(t *testing.T) {
	h, _ := setup()
	r := httptest.NewRequest("POST", "/api/v1/auth/logout", nil)
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
}
func TestStrictBoundedJSON(t *testing.T) {
	for _, tc := range []struct {
		body   string
		status int
		code   string
	}{{`{"email":"u@example.com","password":"pass","extra":true}`, 400, "VALIDATION"}, {`{} {}`, 400, "VALIDATION"}, {`{"email":"` + strings.Repeat("x", 17000) + `"}`, 413, "PAYLOAD_TOO_LARGE"}, {`{`, 400, "VALIDATION"}} {
		h, _ := setup()
		w := request(h, "POST", "/api/v1/auth/login", tc.body, "http://localhost:5173", false)
		if w.Code != tc.status {
			t.Fatalf("want %d got %d %s", tc.status, w.Code, w.Body.String())
		}
		errorCode(t, w, tc.code)
	}
}
func TestLoginCookieIsHttpOnlyAndHasServerSideHash(t *testing.T) {
	h, f := setup()
	hash, err := bcrypt.GenerateFromPassword([]byte("strong-password-2026"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	f.hash = string(hash)
	w := request(h, "POST", "/api/v1/auth/login", `{"email":"u@example.com","password":"strong-password-2026"}`, "http://localhost:5173", false)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode || len(cookies[0].Value) != 64 || cookies[0].Value == f.storedSession {
		t.Fatalf("unsafe session cookie %+v", cookies)
	}
	if !strings.Contains(w.Body.String(), `"demo":true`) {
		t.Fatal("missing demo flag")
	}
}
func TestInfrastructureFailuresAreSanitized(t *testing.T) {
	h, f := setup()
	f.listErr = errors.New("postgres://secret:password@db private SQL")
	w := request(h, "GET", "/api/v1/schedules", "", "", true)
	if w.Code != 500 {
		t.Fatal(w.Code)
	}
	errorCode(t, w, "INTERNAL_ERROR")
	if strings.Contains(w.Body.String(), "password") || strings.Contains(w.Body.String(), "SQL") {
		t.Fatal("leaked private details")
	}
}
func TestQuotaMapsTo429(t *testing.T) {
	h, f := setup()
	f.listErr = domain.Fail("QUOTA_EXCEEDED", "Quota atteint.")
	w := request(h, "GET", "/api/v1/schedules", "", "", true)
	if w.Code != 429 {
		t.Fatal(w.Code)
	}
	errorCode(t, w, "QUOTA_EXCEEDED")
}
func TestInvalidPaginationMapsTo400(t *testing.T) {
	h, _ := setup()
	for _, query := range []string{"page=abc", "pageSize=101", "status=invalid"} {
		w := request(h, "GET", "/api/v1/executions?"+query, "", "", true)
		if w.Code != 400 {
			t.Fatalf("%s %d", query, w.Code)
		}
	}
}
func TestAuthRateLimitIsBoundedAndExpires(t *testing.T) {
	l := &limiter{entries: map[string]limitEntry{}}
	now := time.Now()
	for i := 0; i < 20; i++ {
		if !l.allow("ip", now) {
			t.Fatal("early refusal")
		}
	}
	if l.allow("ip", now) {
		t.Fatal("unbounded limiter")
	}
	if !l.allow("ip", now.Add(6*time.Minute)) {
		t.Fatal("limit did not expire")
	}
	for i := 0; i < 5000; i++ {
		l.allow(domain.NewID(), now)
	}
	if len(l.entries) > 4096 {
		t.Fatalf("unbounded limiter memory %d", len(l.entries))
	}
}
func TestOpenAPIIsAuthenticatedValidJSON(t *testing.T) {
	h, _ := setup()
	w := request(h, "GET", "/api/v1/docs", "", "", true)
	var spec map[string]any
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &spec) != nil || spec["openapi"] != "3.1.0" {
		t.Fatalf("bad OpenAPI %d %s", w.Code, w.Body.String())
	}
}
