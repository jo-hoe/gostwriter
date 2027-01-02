// Package main is the gostwriter server entry point.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/jo-hoe/gostwriter/internal/common"
	appcfg "github.com/jo-hoe/gostwriter/internal/config"
	"github.com/jo-hoe/gostwriter/internal/jobs"
	"github.com/jo-hoe/gostwriter/internal/llm"
	"github.com/jo-hoe/gostwriter/internal/llm/anthropic"
	"github.com/jo-hoe/gostwriter/internal/llm/mock"
	"github.com/jo-hoe/gostwriter/internal/llm/openai"
	"github.com/jo-hoe/gostwriter/internal/naming"
	"github.com/jo-hoe/gostwriter/internal/processor"
	"github.com/jo-hoe/gostwriter/internal/server"
	"github.com/jo-hoe/gostwriter/internal/storage"
	"github.com/jo-hoe/gostwriter/internal/targets"
	b2Target "github.com/jo-hoe/gostwriter/internal/targets/b2"
	githubTarget "github.com/jo-hoe/gostwriter/internal/targets/github"
)

func parseLogLevel(s string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func buildGitHubFileNamer(cfg appcfg.GitHubTargetConfig, httpClient *http.Client) (naming.FileNamer, error) {
	const defaultTpl = `{{ .Timestamp.Format "20060102-150405" }}-{{ .JobID }}.md`

	var base naming.FileNamer
	switch cfg.NamingStrategy {
	case "ai":
		base = naming.NewAINamer(cfg.BasePath, ".md")
	default: // "template"
		var err error
		base, err = naming.NewTemplateNamer(cfg.FilenameTemplate, defaultTpl, cfg.BasePath)
		if err != nil {
			return nil, fmt.Errorf("build template namer: %w", err)
		}
	}

	if cfg.NamingStrategy == "ai" {
		checker := naming.NewGitHubPathChecker(
			httpClient,
			cfg.APIBaseURL,
			cfg.RepositoryOwner,
			cfg.RepositoryName,
			cfg.Branch,
			cfg.Auth.Token,
		)
		return naming.NewCollisionNamer(base, checker, 0), nil
	}
	return base, nil
}

// buildB2FileNamer builds the file namer for the B2 target. The "ai" strategy
// adds collision avoidance backed by HeadObject against the bucket, reusing the
// same S3 client the target uploads with.
func buildB2FileNamer(cfg appcfg.B2TargetConfig, client *s3.Client) (naming.FileNamer, error) {
	const defaultTpl = `{{ .Timestamp.Format "20060102-150405" }}-{{ .JobID }}.md`

	var base naming.FileNamer
	switch cfg.NamingStrategy {
	case "ai":
		base = naming.NewAINamer(cfg.BasePath, ".md")
	default: // "template"
		var err error
		base, err = naming.NewTemplateNamer(cfg.FilenameTemplate, defaultTpl, cfg.BasePath)
		if err != nil {
			return nil, fmt.Errorf("build template namer: %w", err)
		}
	}

	if cfg.NamingStrategy == "ai" {
		checker := naming.NewB2PathChecker(client, cfg.BucketName)
		return naming.NewCollisionNamer(base, checker, 0), nil
	}
	return base, nil
}

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	// Provisional logger during early startup
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	// Load config
	cfg, err := appcfg.Load("")
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	// Reconfigure logger with configured level
	lvl := parseLogLevel(cfg.Server.LogLevel)
	logger = slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: lvl}))
	slog.SetDefault(logger)

	// Store (SQLite)
	store, err := jobs.NewSQLiteStore(cfg.Server.DatabasePath)
	if err != nil {
		return fmt.Errorf("sqlite open: %w", err)
	}
	defer func() { _ = store.Close() }()

	// Uploader
	uploader := storage.NewUploader(cfg.Server.StorageDir)

	// Targets (one or more enabled backends). Each enabled target is registered
	// and receives every transcription.
	reg := targets.NewRegistry()
	if cfg.Target.GitHub.Enabled {
		namer, err := buildGitHubFileNamer(cfg.Target.GitHub, http.DefaultClient)
		if err != nil {
			return fmt.Errorf("build github file namer: %w", err)
		}
		t, err := githubTarget.New("github", cfg.Target.GitHub, namer)
		if err != nil {
			return fmt.Errorf("init github target: %w", err)
		}
		reg.Add(t)
	}
	if cfg.Target.B2.Enabled {
		client := b2Target.NewS3Client(cfg.Target.B2)
		namer, err := buildB2FileNamer(cfg.Target.B2, client)
		if err != nil {
			return fmt.Errorf("build b2 file namer: %w", err)
		}
		t, err := b2Target.New("b2", cfg.Target.B2, namer)
		if err != nil {
			return fmt.Errorf("init b2 target: %w", err)
		}
		t.WithS3Client(client)
		reg.Add(t)
	}
	if len(reg.Names()) == 0 {
		return fmt.Errorf("no enabled target configured")
	}

	// LLM client
	var llmClient llm.Client
	switch cfg.LLM.Provider {
	case "mock":
		llmClient = mock.New(cfg.LLM.Mock)
	case "openai":
		llmClient = openai.New(cfg.LLM.OpenAI)
	case "anthropic":
		llmClient = anthropic.New(cfg.LLM.Anthropic)
	default:
		return fmt.Errorf("unsupported llm provider %q", cfg.LLM.Provider)
	}

	// Worker and queue
	worker := processor.New(logger, cfg, store, llmClient, reg)
	queue := jobs.NewQueue(logger, common.DefaultQueueCapacity, cfg.Server.WorkerCount)
	rootCtx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := queue.Start(rootCtx, worker); err != nil {
		return fmt.Errorf("start queue: %w", err)
	}

	// HTTP server
	svc := &server.Service{
		Log:       logger,
		Cfg:       cfg,
		Store:     store,
		Queue:     queue,
		Uploader:  uploader,
		Targets:   reg,
		Processor: worker,
	}
	httpSrv := server.NewHTTPServer(svc)

	// Run server in background
	errCh := make(chan error, 1)
	go func() {
		logger.Info("http server starting", "address", cfg.Server.Addr)
		if err := httpSrv.ListenAndServe(); err != nil && err.Error() != "http: Server closed" {
			errCh <- err
		}
		close(errCh)
	}()

	// Wait for signal or server error
	select {
	case <-rootCtx.Done():
		logger.Info("shutdown signal received")
	case err := <-errCh:
		if err != nil {
			logger.Error("server error", "err", err)
		}
	}

	// Graceful shutdown
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), cfg.Server.ShutdownGrace)
	defer cancelShutdown()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		logger.Warn("http shutdown", "err", err)
	}
	// Stop workers
	queue.Shutdown(cfg.Server.ShutdownGrace)
	logger.Info("server stopped")
	return nil
}
