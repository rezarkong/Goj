package response

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// 业务码
const (
	CodeSuccess          = 0
	CodeInvalidParam     = 10001
	CodeUnauthorized     = 10002
	CodeForbidden        = 10003
	CodeNotFound         = 10004
	CodeConflict         = 10005
	CodeTooManyRequests  = 10006
	CodeDBError          = 20001
	CodeRedisError       = 20002
	CodeInternalError    = 20003
	CodeJudgeCompileErr  = 30001
	CodeJudgeRuntimeErr  = 30002
	CodeJudgeWrongAnswer = 30003
	CodeJudgeTimeLimit   = 30004
	CodeJudgeOutputLimit = 30005
)

type Envelope struct {
	Code      int         `json:"code"`
	Message   string      `json:"message"`
	Data      interface{} `json:"data,omitempty"`
	RequestID string      `json:"request_id,omitempty"`
}

func Success(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, Envelope{
		Code:      CodeSuccess,
		Message:   "ok",
		Data:      data,
		RequestID: c.GetString("request_id"),
	})
}

func Error(c *gin.Context, httpStatus int, code int, message string) {
	c.AbortWithStatusJSON(httpStatus, Envelope{
		Code:      code,
		Message:   message,
		RequestID: c.GetString("request_id"),
	})
}
