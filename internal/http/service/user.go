package service

import (
	crand "crypto/rand"
	"errors"
	"gin_gorm_oj/internal/domain/define"
	"gin_gorm_oj/internal/domain/models"
	"gin_gorm_oj/internal/http/response"
	"gin_gorm_oj/internal/platform/helper"
	"gin_gorm_oj/internal/platform/logger"
	"gin_gorm_oj/internal/usecase"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type publicUserDetails struct {
	Identity    string `json:"identity"`
	Username    string `json:"username"`
	Nickname    string `json:"nickname"`
	Gender      int    `json:"gender"`
	SubmitCount int    `json:"submit_count"`
	PassCount   int    `json:"pass_count"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// GetUserDetails
// @Tags 用户
// @Summary 用户详情
// @Param username query string false "username"
// @Success 200 {string} json "{"code":200,"data":""}"
// @Router /user/details [get]
func GetUserDetails(c *gin.Context) {
	username := c.Query("username")
	if username == "" {
		response.Error(c, 400, response.CodeInvalidParam, "username不能为空")
		return
	}
	data := models.UserBasic{}
	if err := models.DB.Where("username = ?", username).First(&data).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Error(c, 404, response.CodeNotFound, "未找到相关用户")
			return
		}
		response.Error(c, 500, response.CodeDBError, "query user failed")
		return
	}
	response.Success(c, publicUserDetails{
		Identity:    data.Identity,
		Username:    data.Username,
		Nickname:    data.Nickname,
		Gender:      data.Gender,
		SubmitCount: data.SubmitCount,
		PassCount:   data.PassCount,
		CreatedAt:   data.CreatedAt,
		UpdatedAt:   data.UpdatedAt,
	})
}

// UserLogin
// @Tags 用户
// @Summary 登录
// @Param username formData string false "username"
// @Param password formData string false "password"
// @Success 200 {string} json "{"code":200,"data":""}"
// @Router /user/login [post]
func UserLogin(c *gin.Context) {
	username := c.PostForm("username")
	password := c.PostForm("password")
	if username == "" || password == "" {
		response.Error(c, 400, response.CodeInvalidParam, "缺失必要参数")
		return
	}
	data := models.UserBasic{}
	if err := models.DB.Where("username = ?", username).First(&data).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Error(c, 401, response.CodeUnauthorized, "用户名或密码错误")
			return
		}
		response.Error(c, 500, response.CodeDBError, "login query failed")
		return
	}
	if !helper.ComparePassword(data.Password, password) {
		response.Error(c, 401, response.CodeUnauthorized, "用户名或密码错误")
		return
	}
	// Migrate legacy MD5 hash to bcrypt after first successful login.
	if !isBcryptHash(data.Password) {
		if newHash, err := helper.HashPassword(password); err == nil {
			_ = models.DB.Model(&models.UserBasic{}).Where("identity = ?", data.Identity).Update("password", newHash).Error
		}
	}
	token, err := helper.GenerateToken(data.Identity, data.Username, data.Admin)
	if err != nil {
		response.Error(c, 500, response.CodeInternalError, "generate token failed")
		return
	}
	response.Success(c, gin.H{"token": token})
}

// SendCode
// @Tags 用户
// @Summary 发送验证码
// @Param email formData string true "email"
// @Success 200 {string} json "{"code":200, "data":""}"
// @Router /user/send-code [post]
func SendCode(c *gin.Context) {
	email := c.PostForm("email")
	if email == "" {
		response.Error(c, 400, response.CodeInvalidParam, "未输入email")
		return
	}
	code := ""
	for i := 0; i < 6; i++ {
		n, err := crand.Int(crand.Reader, big.NewInt(10))
		if err != nil {
			response.Error(c, 500, response.CodeInternalError, "generate code failed")
			return
		}
		code += strconv.Itoa(int(n.Int64()))
	}
	if err := helper.SendCode(email, code); err != nil {
		logger.L.Error("send verify code failed", "request_id", c.GetString("request_id"), "email", email, "error", err)
		response.Error(c, 500, response.CodeInternalError, "send code failed")
		return
	}
	if err := models.RDB.Set(c.Request.Context(), usecase.VerifyCodeRedisKey(email), code, 60*time.Second).Err(); err != nil {
		response.Error(c, 500, response.CodeRedisError, "cache code failed")
		return
	}
	response.Success(c, gin.H{"email": email})
}

// UserRegister
// @Tags 用户
// @Summary 注册
// @Param username formData string true "username"
// @Param password formData string true "password"
// @Param email formData string true "email"
// @Param code formData string true "code"
// @Param phone formData string false "phone"
// @Success 200 {string} json "{"code":200,"data":""}"
// @Router /user/register [post]
func UserRegister(c *gin.Context) {
	username := c.PostForm("username")
	password := c.PostForm("password")
	email := c.PostForm("email")
	code := c.PostForm("code")
	phone := c.PostForm("phone")
	if email == "" || username == "" || password == "" {
		response.Error(c, 400, response.CodeInvalidParam, "未填写必填项")
		return
	}
	if code == "" {
		response.Error(c, 400, response.CodeInvalidParam, "未填写验证码")
		return
	}
	verifyResult, err := usecase.VerifyAndConsumeRegisterCode(c.Request.Context(), email, code)
	if err != nil {
		response.Error(c, 500, response.CodeRedisError, "verify code failed")
		return
	}
	if verifyResult == -1 {
		response.Error(c, 400, response.CodeInvalidParam, "验证码已失效")
		return
	}
	if verifyResult == 0 {
		response.Error(c, 400, response.CodeInvalidParam, "验证码错误")
		return
	}
	uuid := helper.GenerateUUID()
	passwordHash, err := helper.HashPassword(password)
	if err != nil {
		response.Error(c, 500, response.CodeInternalError, "hash password failed")
		return
	}
	data := models.UserBasic{
		Identity: uuid,
		Username: username,
		Password: passwordHash,
		Nickname: username,
		Email:    email,
		Phone:    phone,
	}
	if err := models.DB.Create(&data).Error; err != nil {
		response.Error(c, 500, response.CodeDBError, "create user failed")
		return
	}
	token, err := helper.GenerateToken(uuid, username, 0)
	if err != nil {
		response.Error(c, 500, response.CodeInternalError, "generate token failed")
		return
	}
	response.Success(c, gin.H{"token": token})
}

// GetRankList
// @Tags 公共方法
// @Summary 获取排名
// @Param page query int false "page"
// @Param size query int false "size"
// @Success 200 {string} json "{"code":200,"data":""}"
// @Router /user/list [get]
func GetRankList(c *gin.Context) {
	page, err := strconv.Atoi(c.DefaultQuery("page", define.DefaultPage))
	if err != nil || page < 1 {
		response.Error(c, 400, response.CodeInvalidParam, "invalid page")
		return
	}
	size, err := strconv.Atoi(c.DefaultQuery("size", define.DefaultSize))
	if err != nil || size < 1 || size > define.MaxPageSize {
		response.Error(c, 400, response.CodeInvalidParam, "invalid size")
		return
	}
	list := []models.UserBasic{}
	var count int64
	if err := models.DB.Model(&[]models.UserBasic{}).Offset((page - 1) * size).Limit(size).Count(&count).Order("pass_count DESC, submit_count DESC").Find(&list).Error; err != nil {
		response.Error(c, 500, response.CodeDBError, "get rank list failed")
		return
	}
	for i := range list {
		list[i].Password = ""
	}
	response.Success(c, gin.H{
		"count": count,
		"list":  list,
		"page":  page,
		"size":  size,
	})
}

// UserUpdate
// @Tags 用户
// @Summary 用户修改
// @Param token header string true "token"
// @Param identity query string true "identity"
// @Param password formData string false "password"
// @Param nickname formData string false "nickname"
// @Param phone formData string false "phone"
// @Param email formData string false "email"
// @Param age formData int false "age"
// @Param gender formData int false "gender"
func UserUpdate(c *gin.Context) {
	userClaimRaw, exists := c.Get("user")
	if !exists {
		response.Error(c, 401, response.CodeUnauthorized, "missing user claim")
		return
	}
	userClaim, ok := userClaimRaw.(*helper.UserClaims)
	if !ok || userClaim == nil {
		response.Error(c, 401, response.CodeUnauthorized, "invalid user claim")
		return
	}

	identity := c.Query("identity")
	if identity == "" {
		identity = userClaim.Identity
	}
	if userClaim.Admin != 1 && userClaim.Identity != identity {
		response.Error(c, 403, response.CodeForbidden, "forbidden")
		return
	}

	password := c.PostForm("password")
	nickname := c.PostForm("nickname")
	phone := c.PostForm("phone")
	email := c.PostForm("email")
	age, _ := strconv.Atoi(c.PostForm("age"))
	gender, _ := strconv.Atoi(c.PostForm("gender"))

	updates := map[string]interface{}{}
	if nickname != "" {
		updates["nickname"] = nickname
	}
	if email != "" {
		updates["email"] = email
	}
	if phone != "" {
		updates["phone"] = phone
	}
	if c.PostForm("age") != "" {
		updates["age"] = age
	}
	if c.PostForm("gender") != "" {
		updates["gender"] = gender
	}
	if password != "" {
		passwordHash, err := helper.HashPassword(password)
		if err != nil {
			response.Error(c, 500, response.CodeInternalError, "hash password failed")
			return
		}
		updates["password"] = passwordHash
	}
	if len(updates) == 0 {
		response.Error(c, 400, response.CodeInvalidParam, "no fields to update")
		return
	}
	if err := models.DB.Model(&models.UserBasic{}).Where("identity = ?", identity).Updates(updates).Error; err != nil {
		response.Error(c, 500, response.CodeDBError, "update user failed")
		return
	}
	response.Success(c, gin.H{"identity": identity})
}

func isBcryptHash(hash string) bool {
	return strings.HasPrefix(hash, "$2a$") || strings.HasPrefix(hash, "$2b$") || strings.HasPrefix(hash, "$2y$")
}
