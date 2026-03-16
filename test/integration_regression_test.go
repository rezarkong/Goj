//go:build integration

package test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gin_gorm_oj/internal/domain/models"
	"gin_gorm_oj/internal/http/response"
	"gin_gorm_oj/internal/http/router"
	"gin_gorm_oj/internal/platform/helper"
	"gin_gorm_oj/internal/queue/judge/queue"
	"gin_gorm_oj/internal/queue/outbox"
	"gin_gorm_oj/internal/usecase"
	"gorm.io/gorm"
)

func TestIntegrationRegisterVerifyCodeSingleUse(t *testing.T) {
	if os.Getenv("RUN_INTEGRATION") != "1" {
		t.Skip("set RUN_INTEGRATION=1 to run integration tests")
	}
	ensureIntegrationReady(t)

	r := router.Router()
	now := time.Now().UnixNano()
	username := fmt.Sprintf("it_once_%d", now)
	email := fmt.Sprintf("it_once_%d@example.com", now)
	password := "P@ssw0rd123"
	verifyCode := "654321"
	verifyKey := "verify:email:" + email

	t.Cleanup(func() {
		_ = models.DB.Where("username = ?", username).Delete(&models.UserBasic{}).Error
		_ = models.RDB.Del(context.Background(), verifyKey).Err()
	})

	if err := models.RDB.Set(context.Background(), verifyKey, verifyCode, time.Minute).Err(); err != nil {
		t.Fatalf("prepare verify code failed: %v", err)
	}

	registerBody := url.Values{
		"username": {username},
		"password": {password},
		"email":    {email},
		"code":     {verifyCode},
	}.Encode()

	w, registerResp := performIntegrationRequest(r, http.MethodPost, "/user/register", registerBody)
	if w.Code != http.StatusOK || registerResp.Code != 0 {
		t.Fatalf("first register failed: status=%d body=%s", w.Code, w.Body.String())
	}

	w2, registerResp2 := performIntegrationRequest(r, http.MethodPost, "/user/register", registerBody)
	if w2.Code != http.StatusBadRequest || registerResp2.Code != response.CodeInvalidParam || registerResp2.Message != "验证码已失效" {
		t.Fatalf("expected verify code consumed, got status=%d code=%d msg=%s body=%s", w2.Code, registerResp2.Code, registerResp2.Message, w2.Body.String())
	}
}

func TestIntegrationOutboxPublishByEventKeyNoDuplicate(t *testing.T) {
	if os.Getenv("RUN_INTEGRATION") != "1" {
		t.Skip("set RUN_INTEGRATION=1 to run integration tests")
	}
	ensureIntegrationReady(t)

	ctx := context.Background()
	stream := fmt.Sprintf("judge.submit.stream.it.%d", time.Now().UnixNano())
	t.Setenv("JUDGE_STREAM_NAME", stream)

	submitID := helper.GenerateUUID()
	task := judgequeue.SubmitTask{
		SubmitID:     submitID,
		ProblemID:    "it-problem",
		UserIdentity: "it-user",
		CodeType:     6,
		CodeBase64:   judgequeue.EncodeCode([]byte("package main\nfunc main(){}\n")),
		Attempt:      1,
	}

	if err := models.DB.Transaction(func(tx *gorm.DB) error {
		return outbox.CreateSubmitEvent(tx, task)
	}); err != nil {
		t.Fatalf("create outbox event failed: %v", err)
	}
	t.Cleanup(func() {
		_ = models.RDB.Del(context.Background(), stream).Err()
		_ = models.DB.Where("event_key = ?", submitID).Delete(&models.OutboxEvent{}).Error
	})

	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if err := outbox.PublishByEventKey(ctx, submitID); err != nil {
				errs <- err
			}
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("publish by event key failed: %v", err)
	}

	msgs, err := models.RDB.XRange(ctx, stream, "-", "+").Result()
	if err != nil {
		t.Fatalf("xrange failed: %v", err)
	}
	count := 0
	for _, msg := range msgs {
		if fmt.Sprint(msg.Values["submit_id"]) == submitID {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected exactly one stream message, got=%d total=%d", count, len(msgs))
	}

	event := models.OutboxEvent{}
	if err := models.DB.Where("event_key = ?", submitID).First(&event).Error; err != nil {
		t.Fatalf("query outbox event failed: %v", err)
	}
	if event.Status != models.OutboxStatusPublished {
		t.Fatalf("unexpected outbox status: got=%d want=%d", event.Status, models.OutboxStatusPublished)
	}
}

func TestIntegrationOutboxPublishPendingAndByEventKeyNoDuplicate(t *testing.T) {
	if os.Getenv("RUN_INTEGRATION") != "1" {
		t.Skip("set RUN_INTEGRATION=1 to run integration tests")
	}
	ensureIntegrationReady(t)

	ctx := context.Background()
	stream := fmt.Sprintf("judge.submit.stream.it.mix.%d", time.Now().UnixNano())
	t.Setenv("JUDGE_STREAM_NAME", stream)

	submitID := helper.GenerateUUID()
	task := judgequeue.SubmitTask{
		SubmitID:     submitID,
		ProblemID:    "it-problem-mix",
		UserIdentity: "it-user-mix",
		CodeType:     6,
		CodeBase64:   judgequeue.EncodeCode([]byte("package main\nfunc main(){}\n")),
		Attempt:      1,
	}
	if err := models.DB.Transaction(func(tx *gorm.DB) error {
		return outbox.CreateSubmitEvent(tx, task)
	}); err != nil {
		t.Fatalf("create outbox event failed: %v", err)
	}
	t.Cleanup(func() {
		_ = models.RDB.Del(context.Background(), stream).Err()
		_ = models.DB.Where("event_key = ?", submitID).Delete(&models.OutboxEvent{}).Error
	})

	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make(chan error, 16)

	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if err := outbox.PublishByEventKey(ctx, submitID); err != nil {
				errs <- err
			}
		}()
	}
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if _, err := outbox.PublishPending(ctx, 100); err != nil {
				errs <- err
			}
		}()
	}

	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent publish failed: %v", err)
	}

	msgs, err := models.RDB.XRange(ctx, stream, "-", "+").Result()
	if err != nil {
		t.Fatalf("xrange failed: %v", err)
	}
	count := 0
	for _, msg := range msgs {
		if fmt.Sprint(msg.Values["submit_id"]) == submitID {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected exactly one stream message, got=%d total=%d", count, len(msgs))
	}

	event := models.OutboxEvent{}
	if err := models.DB.Where("event_key = ?", submitID).First(&event).Error; err != nil {
		t.Fatalf("query outbox event failed: %v", err)
	}
	if event.Status != models.OutboxStatusPublished {
		t.Fatalf("unexpected outbox status: got=%d want=%d", event.Status, models.OutboxStatusPublished)
	}
}

func TestIntegrationVerifyCodeConcurrentConsume(t *testing.T) {
	if os.Getenv("RUN_INTEGRATION") != "1" {
		t.Skip("set RUN_INTEGRATION=1 to run integration tests")
	}
	ensureIntegrationReady(t)

	email := fmt.Sprintf("it_verify_race_%d@example.com", time.Now().UnixNano())
	key := usecase.VerifyCodeRedisKey(email)
	code := "135790"
	if err := models.RDB.Set(context.Background(), key, code, time.Minute).Err(); err != nil {
		t.Fatalf("prepare code failed: %v", err)
	}
	t.Cleanup(func() {
		_ = models.RDB.Del(context.Background(), key).Err()
	})

	var success int32
	var wrong int32
	var expired int32
	var failed int32
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := usecase.VerifyAndConsumeRegisterCode(context.Background(), email, code)
			if err != nil {
				atomic.AddInt32(&failed, 1)
				return
			}
			switch res {
			case 1:
				atomic.AddInt32(&success, 1)
			case 0:
				atomic.AddInt32(&wrong, 1)
			case -1:
				atomic.AddInt32(&expired, 1)
			default:
				atomic.AddInt32(&failed, 1)
			}
		}()
	}
	wg.Wait()
	if failed > 0 {
		t.Fatalf("unexpected failures: failed=%d", failed)
	}
	if success != 1 {
		t.Fatalf("expected exactly one success, got=%d expired=%d wrong=%d", success, expired, wrong)
	}
}
