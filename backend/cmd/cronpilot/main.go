package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"cronpilot/internal/application"
	"cronpilot/internal/config"
	"cronpilot/internal/httpapi"
	"cronpilot/internal/outbound"
	"cronpilot/internal/postgres"
	"golang.org/x/crypto/bcrypt"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("process_failed", "error", err.Error())
		os.Exit(1)
	}
}
func run() error {
	mode := "api"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	if mode == "healthcheck" {
		port := "8080"
		if addr := os.Getenv("HTTP_ADDR"); addr != "" {
			_, p, e := net.SplitHostPort(addr)
			if e != nil {
				return errors.New("invalid HTTP_ADDR")
			}
			port = p
		}
		c := http.Client{Timeout: 3 * time.Second}
		r, e := c.Get("http://" + net.JoinHostPort("127.0.0.1", port) + "/health/ready")
		if e != nil {
			return errors.New("readiness probe failed")
		}
		defer r.Body.Close()
		if r.StatusCode != 200 {
			return errors.New("database unavailable")
		}
		return nil
	}
	if mode != "api" && mode != "worker" && mode != "scheduler" && mode != "migrate" && mode != "all" {
		return errors.New("usage: cronpilot [api|worker|scheduler|migrate|all|healthcheck]")
	}
	cfg, e := config.Load()
	if e != nil {
		return e
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	store, e := postgres.New(ctx, cfg.DatabaseURL)
	if e != nil {
		return errors.New("cannot connect to PostgreSQL")
	}
	defer store.Close()
	if mode == "migrate" {
		if e = store.Migrate(ctx); e != nil {
			return e
		}
		if cfg.Demo {
			hash, e := bcrypt.GenerateFromPassword([]byte("CronPilot-Demo-2026!"), bcrypt.DefaultCost)
			if e != nil {
				return e
			}
			if e = store.SeedDemo(ctx, string(hash)); e != nil {
				return e
			}
		}
		slog.Info("migrations_complete", "demo", cfg.Demo)
		return nil
	}
	client := outbound.New(cfg.Demo)
	service := application.New(store, client, client, cfg.Demo)
	var wg sync.WaitGroup
	loop := func(name string, interval time.Duration, fn func(context.Context) error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ticker := time.NewTicker(interval)
			defer ticker.Stop()
			for {
				if e := fn(ctx); e != nil && ctx.Err() == nil {
					slog.Error("background_iteration_failed", "process", name)
				}
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				}
			}
		}()
	}
	if mode == "scheduler" || mode == "all" {
		loop("scheduler", time.Second, func(ctx context.Context) error {
			n, e := service.Tick(ctx)
			if n > 0 {
				slog.Info("occurrences_created", "count", n)
			}
			return e
		})
	}
	if mode == "worker" || mode == "all" {
		for i := 0; i < 4; i++ {
			loop("worker", 500*time.Millisecond, func(ctx context.Context) error { _, e := service.WorkOnce(ctx); return e })
		}
	}
	if mode == "api" || mode == "all" {
		srv := &http.Server{Addr: cfg.Addr, Handler: httpapi.New(service, cfg.Origin, cfg.Secure), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-ctx.Done()
			shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_ = srv.Shutdown(shutdown)
		}()
		slog.Info("api_started", "address", cfg.Addr, "demo", cfg.Demo)
		e = srv.ListenAndServe()
		if e != nil && !errors.Is(e, http.ErrServerClosed) {
			stop()
			wg.Wait()
			return e
		}
		stop()
	} else {
		<-ctx.Done()
	}
	wg.Wait()
	return nil
}
