//go:build integration

package test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"gin_gorm_oj/internal/domain/define"
	"gin_gorm_oj/internal/domain/models"
	judgeworker "gin_gorm_oj/internal/queue/judge/worker"
)

func TestIntegrationWorkerClaimSubmitForRunIdempotent(t *testing.T) {
	if os.Getenv("RUN_INTEGRATION") != "1" {
		t.Skip("set RUN_INTEGRATION=1 to run integration tests")
	}
	ensureIntegrationReady(t)

	submitID := fmt.Sprintf("it-claim-%d", time.Now().UnixNano())
	row := models.SubmitBasic{
		Identity:        submitID,
		ProblemIdentity: "it-problem",
		UserIdentity:    "it-user",
		Path:            "code/" + submitID + "/main.go",
		Type:            define.CodeTypeGo,
		Status:          define.SubmitStatusPending,
	}
	if err := models.DB.Create(&row).Error; err != nil {
		t.Fatalf("create submit row failed: %v", err)
	}
	t.Cleanup(func() {
		_ = models.DB.Where("identity = ?", submitID).Delete(&models.SubmitBasic{}).Error
	})

	ok, err := judgeworker.ClaimSubmitForRun(context.Background(), models.DB, submitID, define.SubmitStatusPending, define.SubmitStatusRunning)
	if err != nil {
		t.Fatalf("first claim failed: %v", err)
	}
	if !ok {
		t.Fatalf("first claim should succeed")
	}

	ok2, err := judgeworker.ClaimSubmitForRun(context.Background(), models.DB, submitID, define.SubmitStatusPending, define.SubmitStatusRunning)
	if err != nil {
		t.Fatalf("second claim failed: %v", err)
	}
	if ok2 {
		t.Fatalf("second claim should be rejected")
	}
}
