package main

import (
	"context"
	"errors"
	"gin_gorm_oj/internal/platform/config"
	"gin_gorm_oj/internal/platform/logger"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"gin_gorm_oj/internal/domain/models"
	"gin_gorm_oj/internal/http/router"

	"github.com/gin-gonic/gin"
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

	if mode := os.Getenv("GIN_MODE"); mode != "" {
		gin.SetMode(mode)
	}

	addr := config.GetString("HTTP_ADDR", ":8080")
	readTimeout := time.Duration(config.GetInt("HTTP_READ_TIMEOUT_SEC", 10)) * time.Second
	writeTimeout := time.Duration(config.GetInt("HTTP_WRITE_TIMEOUT_SEC", 30)) * time.Second
	shutdownTimeout := time.Duration(config.GetInt("HTTP_SHUTDOWN_TIMEOUT_SEC", 10)) * time.Second

	srv := &http.Server{
		Addr:         addr,
		Handler:      router.Router(),
		ReadTimeout:  readTimeout,
		WriteTimeout: writeTimeout,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		logger.L.Info("server listening", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.L.Error("start server failed", "error", err)
			log.Fatalf("start server failed: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	logger.L.Info("shutdown signal received")

	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		logger.L.Error("server shutdown failed", "error", err)
		log.Fatalf("server shutdown failed: %v", err)
	}
	logger.L.Info("server stopped")
}
