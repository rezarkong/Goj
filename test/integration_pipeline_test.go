//go:build integration

package test

import (
	"context"
	"os"
	"testing"
	"time"

	"gin_gorm_oj/internal/domain/models"
)

func TestIntegrationDependenciesHealth(t *testing.T) {
	if os.Getenv("RUN_INTEGRATION") != "1" {
		t.Skip("set RUN_INTEGRATION=1 to run integration tests")
	}
	if err := models.InitFromEnv(); err != nil {
		t.Fatalf("init dependencies failed: %v", err)
	}
	defer models.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := models.HealthCheck(ctx); err != nil {
		t.Fatalf("health check failed: %v", err)
	}
}
