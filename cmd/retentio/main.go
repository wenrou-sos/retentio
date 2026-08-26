// 命令 retentio 是数据留存治理系统的可执行入口。
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"retentio/internal/clock"
	"retentio/internal/config"
	"retentio/internal/httpapi"
	"retentio/internal/service"
	"retentio/internal/store"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slogLevel(os.Getenv("RETENTIO_LOG_LEVEL")),
	}))
	if err := run(logger); err != nil {
		logger.Error("服务退出", "error", err)
		os.Exit(1)
	}
}

// run 装配依赖、启动服务并等待优雅退出。
func run(logger *slog.Logger) error {
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	database, err := store.Open(ctx, cfg.DatabasePath)
	if err != nil {
		return err
	}
	defer database.Close()

	deps := service.Dependencies{Repository: database, Transactor: database}
	wallClock := clock.NewRealClock()

	assetService, err := service.NewAssetService(deps, wallClock)
	if err != nil {
		return err
	}
	policyService, err := service.NewPolicyService(deps, wallClock)
	if err != nil {
		return err
	}
	holdService, err := service.NewHoldService(deps, wallClock)
	if err != nil {
		return err
	}
	retentionService, err := service.NewRetentionService(deps, wallClock, cfg.BatchSize, cfg.PurgeMaxAttempts)
	if err != nil {
		return err
	}
	purgeService, err := service.NewPurgeService(deps, wallClock, service.NoopExecutor{}, cfg.BatchSize)
	if err != nil {
		return err
	}
	auditService, err := service.NewAuditService(deps)
	if err != nil {
		return err
	}
	reconciler, err := service.NewReconciler(retentionService, purgeService,
		cfg.ScheduleInterval, cfg.ExecuteInterval, logger)
	if err != nil {
		return err
	}

	handler := httpapi.NewRouter(httpapi.Handlers{
		Repository: database,
		Assets:     assetService,
		Policies:   policyService,
		Holds:      holdService,
		Retention:  retentionService,
		Purge:      purgeService,
		Audit:      auditService,
		Logger:     logger,
	})
	server := &http.Server{
		Addr:              cfg.Address,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go reconciler.RunScheduler(ctx)
	go reconciler.RunExecutor(ctx)

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("HTTP 服务已启动", "address", cfg.Address)
		serverErr <- server.ListenAndServe()
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	select {
	case sig := <-stop:
		logger.Info("收到退出信号", "signal", sig.String())
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			cancel()
			return err
		}
	}

	cancel()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return err
	}
	logger.Info("服务已优雅退出")
	return nil
}

// slogLevel 将环境变量字符串转换为日志级别。
func slogLevel(value string) slog.Level {
	switch value {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
