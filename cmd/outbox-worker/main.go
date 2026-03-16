package main

import (
	"context"
	"gin_gorm_oj/internal/platform/config"
	"gin_gorm_oj/internal/platform/logger"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"gin_gorm_oj/internal/domain/models"
	"gin_gorm_oj/internal/queue/outbox"
)

func main() {
	if err := config.LoadDotEnvIfExists(); err != nil {
		logger.L.Error("load .env failed", "error", err)
		log.Fatalf("load .env failed: %v", err)
	}
	logger.ConfigureFromEnv()
	if err := config.Validate(); err != nil {
		logger.L.Error("config validation failed", "error", err)
		log.Fatalf("config validation failed: %v", err)
	}
	if err := models.InitFromEnv(); err != nil {
		logger.L.Error("init dependencies failed", "error", err)
		log.Fatalf("init dependencies failed: %v", err)
	}
	defer func() {
		if err := models.Close(); err != nil {
			logger.L.Error("close dependencies failed", "error", err)
		}
	}()

	interval := time.Duration(config.GetInt("OUTBOX_POLL_INTERVAL_SEC", 2)) * time.Second
	if interval <= 0 {
		interval = 2 * time.Second
	}
	limit := config.GetInt("OUTBOX_BATCH_SIZE", 100)
	if limit < 1 {
		limit = 100
	}

	cleanupInterval := time.Duration(config.GetInt("OUTBOX_CLEANUP_INTERVAL_SEC", 60)) * time.Second
	if cleanupInterval <= 0 {
		cleanupInterval = 60 * time.Second
	}
	cleanupTicker := time.NewTicker(cleanupInterval)
	defer cleanupTicker.Stop()
	retentionHours := config.GetInt("OUTBOX_RETENTION_HOURS", 168)
	if retentionHours < 1 {
		retentionHours = 168
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-stop:
			logger.L.Info("outbox-worker shutdown signal received")
			return
		case <-ticker.C:
			n, err := outbox.PublishPending(ctx, limit)
			if err != nil {
				logger.L.Error("publish pending outbox failed", "error", err)
				continue
			}
			if n > 0 {
				logger.L.Info("published outbox events", "count", n)
			}
		case <-cleanupTicker.C:
			deleted, err := outbox.CleanupOld(ctx, time.Duration(retentionHours)*time.Hour, 1000)
			if err != nil {
				logger.L.Error("cleanup outbox failed", "error", err)
				continue
			}
			if deleted > 0 {
				logger.L.Info("cleanup outbox done", "deleted", deleted)
			}
		}
	}
}
