package middlewares

import (
	"gin_gorm_oj/internal/platform/helper"
	"gin_gorm_oj/internal/http/response"

	"github.com/gin-gonic/gin"
)

// @Param token header string true "Bearer <token>"
// @Security ApiKeyAuth
func AuthUserChecker() gin.HandlerFunc {
	return func(c *gin.Context) {
		auth := getAuthToken(c)
		userClaim, err := helper.AnalysisToken(auth)
		if err != nil {
			response.Error(c, 401, response.CodeUnauthorized, err.Error())
			return
		}
		if userClaim == nil {
			response.Error(c, 401, response.CodeUnauthorized, "invalid token")
			return
		}
		c.Set("user", userClaim)
		c.Next()
	}
}
