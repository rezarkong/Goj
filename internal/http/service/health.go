package service

import (
	"context"
	"time"

	"gin_gorm_oj/internal/domain/models"
	"gin_gorm_oj/internal/http/response"

	"github.com/gin-gonic/gin"
)

// Healthz
// @Tags 公共方法
// @Summary 健康检查
// @Success 200 {string} json "{"code":0,"message":"ok"}"
// @Router /healthz [get]
func Healthz(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	if err := models.HealthCheck(ctx); err != nil {
		response.Error(c, 503, response.CodeInternalError, "unhealthy: "+err.Error())
		return
	}
	response.Success(c, gin.H{"status": "up"})
}
