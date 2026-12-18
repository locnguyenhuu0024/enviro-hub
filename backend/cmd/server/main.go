package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/alerting"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/config"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/edge"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/httpapi"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/ingest"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/notify/telegram"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/platform/db"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/platform/mqtt"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/realtime"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/registry"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out, logs io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: server serve | migrate up|down|status | node add|disable|list|reset-epoch")
	}
	var httpConfig config.HTTP
	var telegramConfig config.Telegram
	switch args[0] {
	case "serve":
		if len(args) != 1 {
			return errors.New("usage: server serve")
		}
		var err error
		httpConfig, err = config.LoadHTTP()
		if err != nil {
			return err
		}
		telegramConfig, err = config.LoadTelegram()
		if err != nil {
			return err
		}
	case "migrate":
		if len(args) != 2 || (args[1] != "up" && args[1] != "down" && args[1] != "status") {
			return errors.New("usage: server migrate up|down|status")
		}
	case "node":
		if len(args) < 2 {
			return errNodeUsage
		}
	default:
		return errors.New("unknown server command")
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return errors.New("invalid database configuration")
	}
	defer pool.Close()

	switch args[0] {
	case "migrate":
		sqlDB := stdlib.OpenDBFromPool(pool)
		defer sqlDB.Close()
		if err := db.Migrate(ctx, sqlDB, args[1], out); err != nil {
			return errors.New("migration " + args[1] + " failed")
		}
		return nil
	case "node":
		return runNode(ctx, store.New(pool), args[1:], out)
	default:
		logger := slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: cfg.LogLevel}))
		return serve(ctx, pool, logger, httpConfig, telegramConfig)
	}
}

func serve(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger, httpConfig config.HTTP, telegramConfig config.Telegram) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if err := pool.Ping(ctx); err != nil {
		return errors.New("database connection failed")
	}
	cfg, err := config.LoadMQTT()
	if err != nil {
		return err
	}
	s := store.New(pool)
	limiter := edge.NewLimiter()
	origins := make(edge.Origins, len(httpConfig.AllowedOrigins))
	for _, origin := range httpConfig.AllowedOrigins {
		origins[origin] = struct{}{}
	}
	hub := realtime.New(httpConfig.APIToken, origins, edge.Proxy{Trusted: httpConfig.TrustedProxies}, limiter)
	defer hub.Close()
	measurements := httpapi.NewMeasurementPublisher(s, hub, logger)
	worker := telegram.New(s, telegramConfig, logger)
	engine := alerting.New(s, nil, logger, telegramConfig.Configured())
	engine.WakeTelegram = worker.Wake
	engine.OnTransition = func(change store.AlertTransition) { httpapi.BroadcastAlertTransition(hub, change) }
	stats := new(ingest.Stats)
	h, err := ingest.New(s, stats, logger)
	if err != nil {
		return err
	}
	h.OnCommitted = func(nodeID string, result store.IngestResult) {
		measurements.Committed(nodeID, result)
		engine.Notify(nodeID)
	}
	metrics, err := registry.LoadMetrics()
	if err != nil {
		return err
	}
	client, err := mqtt.Connect(ctx, cfg, h.HandleMessage, logger)
	if err != nil {
		return err
	}
	defer client.Disconnect(250)

	var alertWorkers sync.WaitGroup
	alertWorkers.Add(4)
	go func() {
		defer alertWorkers.Done()
		measurements.Run(ctx)
	}()
	go func() {
		defer alertWorkers.Done()
		httpapi.WatchLiveness(ctx, s, hub, logger)
	}()
	go func() {
		defer alertWorkers.Done()
		engine.Run(ctx)
	}()
	go func() {
		defer alertWorkers.Done()
		worker.Run(ctx)
	}()
	defer func() {
		cancel()
		alertWorkers.Wait()
	}()

	server := &http.Server{
		Addr: httpConfig.Addr,
		Handler: httpapi.New(httpConfig.APIToken, s, metrics, pool.Ping, client.IsConnectionOpen, httpapi.SystemOptions{
			Version: os.Getenv("APP_VERSION"), TelegramConfigured: telegramConfig.Configured(), RuleEngine: engine,
			Hub: hub, Limiter: limiter, AllowedOrigins: httpConfig.AllowedOrigins,
			TrustedProxies: httpConfig.TrustedProxies, WebDir: httpConfig.WebDir,
		}),
		ReadHeaderTimeout: 10 * time.Second,
	}
	httpDone := make(chan error, 1)
	go func() { httpDone <- server.ListenAndServe() }()

	logged := time.NewTicker(time.Minute)
	defer logged.Stop()
	done := make(chan struct{})
	go func() {
		defer close(done)
		prune := time.NewTicker(time.Hour)
		defer prune.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-prune.C:
				if err := s.PruneIngestKeys(ctx); err != nil && ctx.Err() == nil {
					logger.Error("ingest key pruning failed")
				}
			}
		}
	}()
	for {
		select {
		case <-ctx.Done():
			shutdownCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
			defer stop()
			hub.Close()
			err := server.Shutdown(shutdownCtx)
			if err != nil {
				_ = server.Close()
			}
			<-done
			return err
		case err := <-httpDone:
			cancel()
			<-done
			if errors.Is(err, http.ErrServerClosed) {
				return nil
			}
			return fmt.Errorf("HTTP server: %w", err)
		case <-logged.C:
			logger.Info("ingest counters", "counters", stats.Snapshot())
		}
	}
}
