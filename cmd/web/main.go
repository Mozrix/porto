package main

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/mozrix/portfolio/internal/config"
	"github.com/mozrix/portfolio/internal/handler"
	"github.com/mozrix/portfolio/internal/middleware"
	"github.com/mozrix/portfolio/internal/repository"
	"github.com/mozrix/portfolio/internal/service"
	"github.com/mozrix/portfolio/web"
)

func main() {
	cfg := config.Load()
	logger := newLogger(cfg.Env)

	if err := run(cfg, logger); err != nil {
		logger.Error("server stopped", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func run(cfg config.Config, logger *slog.Logger) error {
	profileRepo := repository.NewEmbeddedProfileRepository(web.FS, "data/profile.json")
	profile, err := profileRepo.GetProfile(context.Background())
	if err != nil {
		return fmt.Errorf("load profile: %w", err)
	}

	templates, err := template.New("portfolio").ParseFS(
		web.FS,
		"templates/*.html",
		"templates/partials/*.html",
	)
	if err != nil {
		return fmt.Errorf("parse templates: %w", err)
	}

	if cfg.GitHubToken == "" {
		logger.Warn("GITHUB_TOKEN is empty; github projects will use fallback data")
	}
	if cfg.SMTPHost == "" || cfg.ContactReceiverEmail == "" {
		logger.Warn("SMTP settings are incomplete; contact delivery will return a configuration error")
	}

	projectRepo := repository.NewGitHubProjectRepository(
		cfg.GitHubToken,
		cfg.GitHubTimeout,
		web.FS,
		"data/fallback_projects.json",
	)
	projectService := service.NewCachedProjectService(
		projectRepo,
		cfg.GitHubUsername,
		cfg.GitHubCacheTTL,
		cfg.GitHubTimeout,
		logger,
	)
	mailer := service.NewSMTPMailer(service.SMTPConfig{
		Host:          cfg.SMTPHost,
		Port:          cfg.SMTPPort,
		Username:      cfg.SMTPUser,
		Password:      cfg.SMTPPass,
		SenderEmail:   cfg.ContactSenderEmail,
		ReceiverEmail: cfg.ContactReceiverEmail,
	}, logger)

	pageHandler := handler.NewPageHandler(templates, profile, projectService, logger)
	projectHandler := handler.NewProjectHandler(pageHandler, projectService, logger)
	contactHandler := handler.NewContactHandler(mailer, pageHandler, logger)

	cvHandler, err := handler.NewCVHandler(web.FS, "assets/cv.pdf", logger)
	if err != nil {
		return fmt.Errorf("load cv: %w", err)
	}

	rateLimiter := middleware.NewRateLimiter(
		3,
		10*time.Minute,
		logger,
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "600")
			pageHandler.RenderPartial(w, r, http.StatusTooManyRequests, "rate_limit_feedback", nil)
		},
	)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", pageHandler.Index)
	mux.HandleFunc("GET /projects", projectHandler.List)
	mux.HandleFunc("GET /cv/download", cvHandler.Download)
	mux.Handle("GET /assets/", http.FileServerFS(web.FS))
	mux.Handle("POST /contact", rateLimiter.Middleware(http.HandlerFunc(contactHandler.Submit)))
	mux.HandleFunc("GET /healthz", healthHandler)
	mux.HandleFunc("/", notFoundHandler)

	handlerChain := middleware.SecurityHeaders(
		middleware.Logging(logger)(
			middleware.Recover(logger)(mux),
		),
	)

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handlerChain,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      45 * time.Second,
		IdleTimeout:       60 * time.Second,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("portfolio server listening",
			slog.String("addr", server.Addr),
			slog.String("env", cfg.Env),
		)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	shutdownSignal, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-serverErr:
		return fmt.Errorf("http server: %w", err)
	case <-shutdownSignal.Done():
		logger.Info("shutdown signal received")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}

	logger.Info("server stopped")
	return nil
}

func newLogger(env string) *slog.Logger {
	options := &slog.HandlerOptions{Level: slog.LevelInfo}
	if strings.EqualFold(env, "production") {
		return slog.New(slog.NewJSONHandler(os.Stdout, options))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, options))
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, `{"status":"ok","service":"mozrix-portfolio"}`)
}

func notFoundHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	_, _ = io.WriteString(w, `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Not found — Mozrix</title><script src="https://cdn.tailwindcss.com"></script></head>
<body class="flex min-h-screen items-center justify-center bg-slate-50 p-6 font-sans text-slate-600">
<main class="max-w-md rounded-lg border border-slate-200 bg-white p-8 text-center shadow-sm">
<p class="font-mono text-[10px] uppercase tracking-[0.18em] text-slate-400">404</p>
<h1 class="mt-3 text-2xl font-bold text-slate-900">Page not found</h1>
<p class="mt-2 text-sm leading-6">The page you are looking for does not exist or has moved.</p>
<a href="/" class="mt-6 inline-flex rounded-lg bg-[#004D98] px-4 py-2.5 text-sm font-semibold text-white">Back to portfolio</a>
</main></body></html>`)
}
