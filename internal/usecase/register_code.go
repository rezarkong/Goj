package usecase

import (
	"context"
	"strings"

	"gin_gorm_oj/internal/domain/models"

	"github.com/redis/go-redis/v9"
)

var verifyCodeConsumeScript = redis.NewScript(`
local current = redis.call("GET", KEYS[1])
if not current then
	return -1
end
if current ~= ARGV[1] then
	return 0
end
redis.call("DEL", KEYS[1])
return 1
`)

func VerifyCodeRedisKey(email string) string {
	return "verify:email:" + strings.TrimSpace(email)
}

func VerifyAndConsumeRegisterCode(ctx context.Context, email, code string) (int, error) {
	res, err := verifyCodeConsumeScript.Run(ctx, models.RDB, []string{VerifyCodeRedisKey(email)}, code).Int()
	if err != nil {
		return 0, err
	}
	return res, nil
}
