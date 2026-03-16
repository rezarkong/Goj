package router

import (
	_ "gin_gorm_oj/docs"
	"gin_gorm_oj/internal/platform/metrics"
	"gin_gorm_oj/internal/http/middlewares"
	"gin_gorm_oj/internal/http/service"
	"time"

	"github.com/gin-gonic/gin"
	swaggerfiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

func Router() *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middlewares.RequestID())
	r.Use(middlewares.AccessLog())
	r.Use(metrics.Gin())
	_ = r.SetTrustedProxies(nil)
	r.Static("/app", "./web")
	r.GET("/", func(c *gin.Context) {
		c.Redirect(302, "/app/")
	})
	r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerfiles.Handler))
	r.GET("/healthz", service.Healthz)

	problem := r.Group("/problem")
	problem.GET("/details", service.GetProblemDetails)
	problem.GET("/list", service.GetProblemList)
	problem.POST("/create", middlewares.AuthAdminChecker(), service.ProblemCreate)
	problem.PUT("/update", middlewares.AuthAdminChecker(), service.ProblemUpdate)

	user := r.Group("/user")
	user.GET("/details", service.GetUserDetails)
	user.POST("/login", middlewares.RateLimitByIP("user_login", middlewares.EnvInt("RL_LOGIN_PER_MIN", 20), time.Minute), service.UserLogin)
	user.POST("/register", service.UserRegister)
	user.POST("/send-code", middlewares.RateLimitByIP("send_code", middlewares.EnvInt("RL_SEND_CODE_PER_MIN", 5), time.Minute), service.SendCode)
	user.GET("/list", service.GetRankList)
	user.PUT("/update", middlewares.AuthUserChecker(), service.UserUpdate)

	r.POST("/submit", middlewares.AuthUserChecker(), middlewares.RateLimitByUserOrIP("submit", middlewares.EnvInt("RL_SUBMIT_PER_MIN", 30), time.Minute), service.SubmitProblem)
	r.GET("/submit/list", service.GetSubmitList)
	r.GET("/submit/details", middlewares.AuthUserChecker(), service.GetSubmitDetails)
	r.GET("/submit/code", middlewares.AuthUserChecker(), service.GetSubmitCode)
	r.GET("/metrics/queue", middlewares.AuthAdminChecker(), service.GetQueueMetrics)
	r.GET("/metrics/app", middlewares.AuthAdminChecker(), service.GetAppMetrics)
	r.GET("/metrics/prometheus", middlewares.AuthAdminChecker(), metrics.Handler())

	category := r.Group("/category")
	category.GET("/list", service.GetCategoryList)
	category.POST("/create", middlewares.AuthAdminChecker(), service.CategoryCreate)
	category.PUT("/update", middlewares.AuthAdminChecker(), service.CategoryUpdate)
	category.DELETE("/delete", middlewares.AuthAdminChecker(), service.CategoryDelete)

	return r
}
