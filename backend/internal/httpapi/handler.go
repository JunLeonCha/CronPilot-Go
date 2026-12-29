package httpapi

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"cronpilot/internal/application"
	"cronpilot/internal/domain"
	"github.com/go-chi/chi/v5"
)

//go:embed openapi.json
var openAPI []byte

type contextKey string

const userKey contextKey = "user"
const requestKey contextKey = "request"
const cookieName = "cronpilot_session"

type handler struct {
	service    *application.Service
	origin     string
	secure     bool
	authLimits *limiter
}

func New(service *application.Service, origin string, secure bool) http.Handler {
	h := &handler{service: service, origin: strings.TrimRight(origin, "/"), secure: secure, authLimits: &limiter{entries: make(map[string]limitEntry)}}
	r := chi.NewRouter()
	r.Use(h.envelope)
	r.Get("/health/live", func(w http.ResponseWriter, r *http.Request) { respond(w, 200, map[string]string{"status": "ok"}) })
	r.Get("/health/ready", func(w http.ResponseWriter, r *http.Request) {
		if err := service.Ready(r.Context()); err != nil {
			respond(w, 503, map[string]string{"status": "unavailable"})
			return
		}
		respond(w, 200, map[string]string{"status": "ready"})
	})
	r.Route("/api/v1", func(r chi.Router) {
		r.With(h.authRateLimit).Post("/auth/register", h.register)
		r.With(h.authRateLimit).Post("/auth/login", h.login)
		r.Group(func(r chi.Router) {
			r.Use(h.authenticate)
			r.Get("/auth/me", h.me)
			r.Post("/auth/logout", h.logout)
			r.Get("/domains", h.domains)
			r.Post("/domains/challenge", h.challenge)
			r.Post("/domains/{id}/verify", h.verify)
			r.Get("/schedules", h.schedules)
			r.Post("/schedules", h.createSchedule)
			r.Patch("/schedules/{id}", h.updateSchedule)
			r.Delete("/schedules/{id}", h.deleteSchedule)
			r.Post("/schedules/{id}/run-now", h.runNow)
			r.Get("/executions", h.executions)
			r.Get("/executions/{id}", h.execution)
			r.Get("/executions/{id}/attempts", h.attempts)
			r.Get("/overview", h.overview)
			r.Get("/docs", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200); _, _ = w.Write(openAPI) })
		})
	})
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		h.failure(w, r, domain.Fail("NOT_FOUND", "Ressource introuvable."))
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		h.failure(w, r, domain.Fail("METHOD_NOT_ALLOWED", "Méthode non autorisée."))
	})
	return r
}

func (h *handler) envelope(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := domain.NewID()
		r = r.WithContext(context.WithValue(r.Context(), requestKey, id))
		w.Header().Set("X-Request-ID", id)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		defer func() {
			if recover() != nil {
				slog.Error("http_panic", "requestId", id)
				h.failure(w, r, errors.New("panic"))
			}
		}()
		if r.Method != "GET" && r.Method != "HEAD" && r.Method != "OPTIONS" {
			origin := r.Header.Get("Origin")
			if (origin != "" && origin != h.origin) || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				h.failure(w, r, domain.Fail("FORBIDDEN", "Origine de la requête refusée."))
				return
			}
			mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if r.ContentLength != 0 && mediaType != "application/json" {
				h.failure(w, r, domain.Fail("VALIDATION", "Content-Type application/json requis."))
				return
			}
		}
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		next.ServeHTTP(w, r)
	})
}

func (h *handler) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookieName)
		if err != nil {
			h.failure(w, r, domain.Fail("UNAUTHORIZED", "Connexion requise."))
			return
		}
		u, err := h.service.Authenticate(r.Context(), c.Value)
		if err != nil {
			h.failure(w, r, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey, u)))
	})
}

func user(r *http.Request) domain.User { u, _ := r.Context().Value(userKey).(domain.User); return u }
func respond(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func items[T any](v []T) map[string]any {
	if v == nil {
		v = []T{}
	}
	return map[string]any{"items": v}
}

func (h *handler) failure(w http.ResponseWriter, r *http.Request, err error) {
	code, message, status := "INTERNAL_ERROR", "Une erreur interne est survenue.", 500
	var fault *domain.Fault
	if errors.As(err, &fault) {
		code, message = fault.Code, fault.Message
		switch code {
		case "VALIDATION":
			status = 400
		case "UNAUTHORIZED":
			status = 401
		case "FORBIDDEN":
			status = 403
		case "NOT_FOUND":
			status = 404
		case "METHOD_NOT_ALLOWED":
			status = 405
		case "CONFLICT":
			status = 409
		case "PAYLOAD_TOO_LARGE":
			status = 413
		case "RATE_LIMITED", "QUOTA_EXCEEDED":
			status = 429
		case "VERIFICATION_FAILED":
			status = 400
		}
	}
	if status == 500 {
		slog.Error("request_failed", "requestId", r.Context().Value(requestKey), "code", code)
	}
	respond(w, status, map[string]any{"error": map[string]any{"code": code, "message": message, "requestId": r.Context().Value(requestKey)}})
}

func (h *handler) decode(w http.ResponseWriter, r *http.Request, v any) bool {
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType != "application/json" {
		h.failure(w, r, domain.Fail("VALIDATION", "Content-Type application/json requis."))
		return false
	}
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			h.failure(w, r, domain.Fail("PAYLOAD_TOO_LARGE", "Corps limité à 16 Kio."))
		} else {
			h.failure(w, r, domain.Fail("VALIDATION", "Corps JSON invalide ou champ inconnu."))
		}
		return false
	}
	if err := d.Decode(new(any)); err != io.EOF {
		h.failure(w, r, domain.Fail("VALIDATION", "Un seul objet JSON est attendu."))
		return false
	}
	return true
}

func (h *handler) setSession(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteStrictMode, MaxAge: 86400, Expires: time.Now().Add(24 * time.Hour)})
}
func (h *handler) register(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email         string `json:"email"`
		Password      string `json:"password"`
		WorkspaceName string `json:"workspaceName"`
	}
	if !h.decode(w, r, &in) {
		return
	}
	u, token, err := h.service.Register(r.Context(), in.Email, in.Password, in.WorkspaceName)
	if err != nil {
		h.failure(w, r, err)
		return
	}
	h.setSession(w, token)
	respond(w, 201, map[string]any{"user": u, "demo": h.service.Mode})
}
func (h *handler) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !h.decode(w, r, &in) {
		return
	}
	u, token, err := h.service.Login(r.Context(), in.Email, in.Password)
	if err != nil {
		h.failure(w, r, err)
		return
	}
	h.setSession(w, token)
	respond(w, 200, map[string]any{"user": u, "demo": h.service.Mode})
}
func (h *handler) me(w http.ResponseWriter, r *http.Request) {
	respond(w, 200, map[string]any{"user": user(r), "demo": h.service.Mode})
}
func (h *handler) logout(w http.ResponseWriter, r *http.Request) {
	c, _ := r.Cookie(cookieName)
	if err := h.service.Logout(r.Context(), c.Value); err != nil {
		h.failure(w, r, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteStrictMode, MaxAge: -1, Expires: time.Unix(1, 0)})
	w.WriteHeader(204)
}
func (h *handler) domains(w http.ResponseWriter, r *http.Request) {
	v, err := h.service.Domains(r.Context(), user(r))
	if err != nil {
		h.failure(w, r, err)
		return
	}
	respond(w, 200, items(v))
}
func (h *handler) challenge(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Hostname string `json:"hostname"`
	}
	if !h.decode(w, r, &in) {
		return
	}
	v, err := h.service.Challenge(r.Context(), user(r), in.Hostname)
	if err != nil {
		h.failure(w, r, err)
		return
	}
	respond(w, 201, v)
}
func (h *handler) verify(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Method string `json:"method"`
	}
	if !h.decode(w, r, &in) {
		return
	}
	v, err := h.service.Verify(r.Context(), user(r), chi.URLParam(r, "id"), in.Method)
	if err != nil {
		h.failure(w, r, err)
		return
	}
	respond(w, 200, v)
}
func (h *handler) schedules(w http.ResponseWriter, r *http.Request) {
	v, err := h.service.Schedules(r.Context(), user(r))
	if err != nil {
		h.failure(w, r, err)
		return
	}
	respond(w, 200, items(v))
}
func (h *handler) createSchedule(w http.ResponseWriter, r *http.Request) {
	var in application.ScheduleInput
	if !h.decode(w, r, &in) {
		return
	}
	v, err := h.service.CreateSchedule(r.Context(), user(r), in)
	if err != nil {
		h.failure(w, r, err)
		return
	}
	respond(w, 201, v)
}
func (h *handler) updateSchedule(w http.ResponseWriter, r *http.Request) {
	var in application.SchedulePatch
	if !h.decode(w, r, &in) {
		return
	}
	v, err := h.service.UpdateSchedule(r.Context(), user(r), chi.URLParam(r, "id"), in)
	if err != nil {
		h.failure(w, r, err)
		return
	}
	respond(w, 200, v)
}
func (h *handler) deleteSchedule(w http.ResponseWriter, r *http.Request) {
	if err := h.service.DeleteSchedule(r.Context(), user(r), chi.URLParam(r, "id")); err != nil {
		h.failure(w, r, err)
		return
	}
	w.WriteHeader(204)
}
func (h *handler) runNow(w http.ResponseWriter, r *http.Request) {
	v, err := h.service.RunNow(r.Context(), user(r), chi.URLParam(r, "id"))
	if err != nil {
		h.failure(w, r, err)
		return
	}
	respond(w, 202, v)
}
func (h *handler) executions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, size := 1, 20
	var err error
	if q.Has("page") {
		page, err = strconv.Atoi(q.Get("page"))
		if err != nil {
			page = 0
		}
	}
	if q.Has("pageSize") {
		size, err = strconv.Atoi(q.Get("pageSize"))
		if err != nil {
			size = 0
		}
	}
	v, total, err := h.service.Executions(r.Context(), user(r), q.Get("scheduleId"), q.Get("status"), page, size)
	if err != nil {
		h.failure(w, r, err)
		return
	}
	if v == nil {
		v = []domain.Execution{}
	}
	respond(w, 200, map[string]any{"items": v, "total": total, "page": page, "pageSize": size})
}
func (h *handler) attempts(w http.ResponseWriter, r *http.Request) {
	v, err := h.service.Attempts(r.Context(), user(r), chi.URLParam(r, "id"))
	if err != nil {
		h.failure(w, r, err)
		return
	}
	respond(w, 200, items(v))
}

func (h *handler) execution(w http.ResponseWriter, r *http.Request) {
	v, err := h.service.Execution(r.Context(), user(r), chi.URLParam(r, "id"))
	if err != nil {
		h.failure(w, r, err)
		return
	}
	respond(w, 200, v)
}
func (h *handler) overview(w http.ResponseWriter, r *http.Request) {
	v, err := h.service.Overview(r.Context(), user(r))
	if err != nil {
		h.failure(w, r, err)
		return
	}
	respond(w, 200, v)
}

type limitEntry struct {
	count int
	reset time.Time
}
type limiter struct {
	mu      sync.Mutex
	entries map[string]limitEntry
}

func (l *limiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.entries) >= 4096 {
		for k, v := range l.entries {
			if !now.Before(v.reset) {
				delete(l.entries, k)
			}
		}
		if len(l.entries) >= 4096 {
			if _, ok := l.entries[key]; !ok {
				return false
			}
		}
	}
	v := l.entries[key]
	if !now.Before(v.reset) {
		v = limitEntry{reset: now.Add(5 * time.Minute)}
	}
	v.count++
	l.entries[key] = v
	return v.count <= 20
}
func (h *handler) authRateLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		if !h.authLimits.allow(host, time.Now()) {
			w.Header().Set("Retry-After", "300")
			h.failure(w, r, domain.Fail("RATE_LIMITED", "Trop de tentatives. Réessayez dans cinq minutes."))
			return
		}
		next.ServeHTTP(w, r)
	})
}
