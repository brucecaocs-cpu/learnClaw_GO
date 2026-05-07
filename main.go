package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"

	"learnClaw_GO/agent"
	"learnClaw_GO/config"
	"learnClaw_GO/provider"
	"learnClaw_GO/server"
)

func main() {
	slog.Info("learnClaw_GO starting...")

	cfg, err := config.LoadConfigWithEnv("config.yaml")
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.Redis.Addr,
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.DB,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var effectiveRdb *redis.Client
	if err := rdb.Ping(ctx).Err(); err != nil {
		slog.Warn("redis connection failed, starting with file-based storage", "error", err)
		rdb.Close()
		effectiveRdb = nil
	} else {
		effectiveRdb = rdb
	}

	llmProvider := provider.NewAnthropicProvider(
		cfg.LLM.AuthToken,
		cfg.LLM.BaseURL,
		cfg.LLM.Model,
		cfg.Agent.MaxTokens,
		cfg.Agent.Temperature,
	)

	workspace := "workspace"
	skillsDir := "skills"

	agentLoop, err := agent.NewAgentLoop(
		workspace,
		llmProvider,
		effectiveRdb,
		cfg.Agent.MaxToolIterations,
		cfg.Agent.ContextWindowTokens,
		cfg.Agent.MaxTokens,
		cfg.Agent.Timezone,
		skillsDir,
		cfg.Tavily.APIKey,
		cfg.OpenMAIC.BaseURL,
		cfg.OpenMAIC.AccessCode,
	)
	if err != nil {
		slog.Error("failed to create agent loop", "error", err)
		os.Exit(1)
	}

	srv := server.NewServer(agentLoop, cfg)
	handler := server.SetupRouter(srv)

	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	httpServer := &http.Server{
		Addr:         addr,
		Handler:      handler,
		ReadTimeout:  120 * time.Second,
		WriteTimeout: 120 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		slog.Info("server listening", "addr", addr)
		slog.Info("Web UI", "url", fmt.Sprintf("http://localhost:%d", cfg.Server.Port))
		slog.Info("API docs", "url", fmt.Sprintf("http://localhost:%d/api/users", cfg.Server.Port))
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	slog.Info("shutting down server...")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		slog.Error("server shutdown error", "error", err)
	}
	if effectiveRdb != nil {
		if err := effectiveRdb.Close(); err != nil {
			slog.Error("redis close error", "error", err)
		}
	}

	slog.Info("server stopped")
}
