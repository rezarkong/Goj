package judgequeue

import (
	"context"
	"encoding/base64"
	"errors"
	"gin_gorm_oj/internal/platform/config"
	"strings"

	"gin_gorm_oj/internal/domain/models"

	"github.com/redis/go-redis/v9"
)

const (
	defaultStream = "judge.submit.stream"
	defaultGroup  = "judge.submit.group"
	defaultDLQ    = "judge.submit.dlq"
)

type SubmitTask struct {
	SubmitID     string
	ProblemID    string
	UserIdentity string
	CodeType     int
	CodeBase64   string
	CodePath     string
	Attempt      int
}

func StreamName() string {
	return getEnv("JUDGE_STREAM_NAME", defaultStream)
}

func GroupName() string {
	return getEnv("JUDGE_STREAM_GROUP", defaultGroup)
}

func DLQStreamName() string {
	return getEnv("JUDGE_DLQ_STREAM_NAME", defaultDLQ)
}

func Enqueue(ctx context.Context, task SubmitTask) error {
	if task.Attempt <= 0 {
		task.Attempt = 1
	}
	if models.RDB == nil {
		return errors.New("redis client is nil")
	}
	return models.RDB.XAdd(ctx, &redis.XAddArgs{
		Stream: StreamName(),
		Values: buildTaskValues(task),
	}).Err()
}

func buildTaskValues(task SubmitTask) map[string]interface{} {
	values := map[string]interface{}{
		"submit_id":     task.SubmitID,
		"problem_id":    task.ProblemID,
		"user_identity": task.UserIdentity,
		"type":          task.CodeType,
		"code_path":     task.CodePath,
		"attempt":       task.Attempt,
	}
	if strings.TrimSpace(task.CodeBase64) != "" {
		values["code"] = task.CodeBase64
	}
	return values
}

func EnqueueDLQ(ctx context.Context, task SubmitTask, reason string) error {
	if models.RDB == nil {
		return errors.New("redis client is nil")
	}
	return models.RDB.XAdd(ctx, &redis.XAddArgs{
		Stream: DLQStreamName(),
		Values: buildDLQValues(task, reason),
	}).Err()
}

func buildDLQValues(task SubmitTask, reason string) map[string]interface{} {
	values := buildTaskValues(task)
	values["reason"] = reason
	return values
}

func EncodeCode(code []byte) string {
	return base64.StdEncoding.EncodeToString(code)
}

func DecodeCode(codeBase64 string) ([]byte, error) {
	return base64.StdEncoding.DecodeString(codeBase64)
}

func EnsureGroup(ctx context.Context) error {
	stream := StreamName()
	group := GroupName()
	// Use "0" so a newly created group can consume backlog messages that
	// were produced before judge_worker started.
	err := models.RDB.XGroupCreateMkStream(ctx, stream, group, "0").Err()
	if err != nil && !strings.Contains(err.Error(), "BUSYGROUP") {
		return err
	}

	// Optional one-time migration for legacy groups created with "$".
	if config.GetBool("JUDGE_GROUP_FORCE_SETID_ZERO", false) {
		if err := models.RDB.XGroupSetID(ctx, stream, group, "0").Err(); err != nil && !strings.Contains(strings.ToUpper(err.Error()), "NOGROUP") {
			return err
		}
	}
	return nil
}

func getEnv(key, fallback string) string {
	return config.GetString(key, fallback)
}
