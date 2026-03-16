package service

import (
	"encoding/json"
	"errors"
	"gin_gorm_oj/internal/domain/define"
	"gin_gorm_oj/internal/domain/models"
	"gin_gorm_oj/internal/http/response"
	"gin_gorm_oj/internal/platform/config"
	"gin_gorm_oj/internal/platform/helper"
	"gin_gorm_oj/internal/platform/logger"
	"gin_gorm_oj/internal/queue/judge/queue"
	"gin_gorm_oj/internal/queue/outbox"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const defaultMaxCodeBytes = 128 * 1024
const defaultIdempotencyTTL = 10 * time.Minute

type publicSubmitListItem struct {
	Identity        string               `json:"identity"`
	ProblemIdentity string               `json:"problem_identity"`
	UserIdentity    string               `json:"user_identity"`
	Type            int                  `json:"type"`
	Status          int                  `json:"status"`
	Time            int                  `json:"time"`
	Memory          int                  `json:"memory"`
	CreatedAt       time.Time            `json:"created_at"`
	User            *publicSubmitUser    `json:"user,omitempty"`
	Problem         *publicSubmitProblem `json:"problem,omitempty"`
}

type publicSubmitUser struct {
	Identity    string `json:"identity"`
	Username    string `json:"username"`
	Nickname    string `json:"nickname"`
	SubmitCount int    `json:"submit_count"`
	PassCount   int    `json:"pass_count"`
}

type publicSubmitProblem struct {
	Identity   string `json:"identity"`
	Title      string `json:"title"`
	Author     string `json:"author"`
	MaxRuntime int    `json:"max_runtime"`
	MaxMemory  int    `json:"max_memory"`
}

type submitDetailsResponse struct {
	Identity        string               `json:"identity"`
	ProblemIdentity string               `json:"problem_identity"`
	UserIdentity    string               `json:"user_identity"`
	Type            int                  `json:"type"`
	Status          int                  `json:"status"`
	Time            int                  `json:"time"`
	Memory          int                  `json:"memory"`
	CreatedAt       time.Time            `json:"created_at"`
	User            *publicSubmitUser    `json:"user,omitempty"`
	Problem         *publicSubmitProblem `json:"problem,omitempty"`
}

type submitCodeResponse struct {
	SubmitID string `json:"submit_id"`
	Type     int    `json:"type"`
	Code     string `json:"code"`
}

// GetSubmitList
// @Tags 公共方法
// @Summary 获取提交列表
// @Param page query int false "page"
// @Param size query int false "size"
// @Param problem_identity query string false "问题id"
// @Param user_identity query string false "用户id"
// @Param status query int false "代码状态"
// @Success 200 {string} json "{"code":200,"data":""}"
// @Router /submit/list [get]
func GetSubmitList(c *gin.Context) {
	page, err := strconv.Atoi(c.DefaultQuery("page", define.DefaultPage))
	if err != nil || page < 1 {
		response.Error(c, http.StatusBadRequest, response.CodeInvalidParam, "invalid page")
		return
	}
	size, err := strconv.Atoi(c.DefaultQuery("size", define.DefaultSize))
	if err != nil || size < 1 || size > config.GetInt("MAX_PAGE_SIZE", 100) {
		response.Error(c, http.StatusBadRequest, response.CodeInvalidParam, "invalid size")
		return
	}
	problemIdentity := c.Query("problem_identity")
	userIdentity := c.Query("user_identity")
	cursorRaw := strings.TrimSpace(c.Query("cursor"))
	status, err := strconv.Atoi(c.DefaultQuery("status", "0"))
	if err != nil || status < 0 {
		response.Error(c, http.StatusBadRequest, response.CodeInvalidParam, "invalid status")
		return
	}

	tx := models.GetSubmitList(problemIdentity, userIdentity, status)
	list := []models.SubmitBasic{}
	if cursorRaw != "" {
		cursor, err := parseListCursor(cursorRaw)
		if err != nil {
			response.Error(c, http.StatusBadRequest, response.CodeInvalidParam, "invalid cursor")
			return
		}
		tx = tx.Where(
			"(submit_basic.created_at < ?) OR (submit_basic.created_at = ? AND submit_basic.identity < ?)",
			cursor.CreatedAt, cursor.CreatedAt, cursor.Identity,
		)
		if err := tx.Limit(size + 1).Find(&list).Error; err != nil {
			response.Error(c, http.StatusInternalServerError, response.CodeDBError, "query submit list failed")
			return
		}
		hasMore := len(list) > size
		if hasMore {
			list = list[:size]
		}
		nextCursor := ""
		if hasMore && len(list) > 0 {
			last := list[len(list)-1]
			nextCursor = buildListCursor(last.CreatedAt, last.Identity)
		}
		response.Success(c, gin.H{
			"size":        size,
			"list":        buildPublicSubmitList(list),
			"has_more":    hasMore,
			"next_cursor": nextCursor,
		})
		return
	}

	var count int64
	if err := tx.Count(&count).Offset((page - 1) * size).Limit(size).Find(&list).Error; err != nil {
		response.Error(c, http.StatusInternalServerError, response.CodeDBError, "query submit list failed")
		return
	}
	response.Success(c, gin.H{
		"page":  page,
		"size":  size,
		"count": count,
		"list":  buildPublicSubmitList(list),
	})
}

// GetSubmitDetails
// @Tags 公共方法
// @Summary 获取提交详情
// @Param token header string true "token"
// @Param identity query string true "提交id"
// @Success 200 {string} json "{"code":200,"data":""}"
// @Router /submit/details [get]
func GetSubmitDetails(c *gin.Context) {
	identity := c.Query("identity")
	if identity == "" {
		response.Error(c, http.StatusBadRequest, response.CodeInvalidParam, "identity is required")
		return
	}
	submit, ok := loadAuthorizedSubmit(c, identity, true)
	if !ok {
		return
	}
	response.Success(c, buildSubmitDetailsResponse(submit))
}

// GetSubmitCode
// @Tags 用户私有
// @Summary 获取提交源码
// @Param token header string true "token"
// @Param identity query string true "提交id"
// @Success 200 {string} json "{"code":200,"data":""}"
// @Router /submit/code [get]
func GetSubmitCode(c *gin.Context) {
	identity := c.Query("identity")
	if identity == "" {
		response.Error(c, http.StatusBadRequest, response.CodeInvalidParam, "identity is required")
		return
	}
	submit, ok := loadAuthorizedSubmit(c, identity, false)
	if !ok {
		return
	}
	codePath, err := resolveSubmitCodePath(submit)
	if err != nil {
		response.Error(c, http.StatusForbidden, response.CodeForbidden, "invalid code path")
		return
	}
	code, err := os.ReadFile(codePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			response.Error(c, http.StatusNotFound, response.CodeNotFound, "code file not found")
			return
		}
		response.Error(c, http.StatusInternalServerError, response.CodeInternalError, "read code failed")
		return
	}
	response.Success(c, submitCodeResponse{
		SubmitID: submit.Identity,
		Type:     submit.Type,
		Code:     string(code),
	})
}

// SubmitProblem
// @Tags 用户私有
// @Summary 代码提交
// @Param token header string true "token"
// @Param problem_identity query string true "problem_identity"
// @Param code body string true "code"
// @Param type query int true "type"
// @Success 200 {string} json "{"code":200, "data":""}"
// @Router /submit [post]
func SubmitProblem(c *gin.Context) {
	problemID := strings.TrimSpace(c.Query("problem_identity"))
	codeType := define.CodeTypeGo
	codeTypeRaw := strings.TrimSpace(c.Query("type"))
	if codeTypeRaw == "" {
		codeTypeRaw = strings.TrimSpace(c.Query("code_type"))
	}
	var code []byte
	contentType := strings.ToLower(c.ContentType())
	switch contentType {
	case "application/json":
		var payload struct {
			ProblemIdentity string `json:"problem_identity"`
			Code            string `json:"code"`
			Type            int    `json:"type"`
		}
		if err := c.ShouldBindJSON(&payload); err != nil {
			response.Error(c, http.StatusBadRequest, response.CodeInvalidParam, "请求体格式错误")
			return
		}
		if problemID == "" {
			problemID = strings.TrimSpace(payload.ProblemIdentity)
		}
		if codeTypeRaw == "" && payload.Type > 0 {
			codeTypeRaw = strconv.Itoa(payload.Type)
		}
		code = []byte(payload.Code)
	case "application/x-www-form-urlencoded", "multipart/form-data":
		if problemID == "" {
			problemID = strings.TrimSpace(c.PostForm("problem_identity"))
		}
		if codeTypeRaw == "" {
			codeTypeRaw = strings.TrimSpace(c.PostForm("type"))
		}
		if codeTypeRaw == "" {
			codeTypeRaw = strings.TrimSpace(c.PostForm("code_type"))
		}
		code = []byte(c.PostForm("code"))
	default:
		raw, err := io.ReadAll(c.Request.Body)
		if err != nil {
			response.Error(c, http.StatusBadRequest, response.CodeInvalidParam, "读取代码失败")
			return
		}
		code = raw
	}
	if codeTypeRaw != "" {
		n, err := strconv.Atoi(codeTypeRaw)
		if err != nil || n < define.CodeTypeC || n > define.CodeTypeRust {
			response.Error(c, http.StatusBadRequest, response.CodeInvalidParam, "invalid code type")
			return
		}
		codeType = n
	}
	if problemID == "" {
		response.Error(c, http.StatusBadRequest, response.CodeInvalidParam, "problem_identity不能为空")
		return
	}
	if len(code) == 0 {
		response.Error(c, http.StatusBadRequest, response.CodeInvalidParam, "读取代码失败")
		return
	}
	if len(code) > config.GetInt("JUDGE_MAX_CODE_BYTES", defaultMaxCodeBytes) {
		response.Error(c, http.StatusBadRequest, response.CodeInvalidParam, "代码体积超过限制")
		return
	}

	var count int64
	if err := models.DB.Model(&models.ProblemBasic{}).Where("identity = ?", problemID).Count(&count).Error; err != nil {
		response.Error(c, http.StatusInternalServerError, response.CodeDBError, "query problem failed")
		return
	}
	if count == 0 {
		response.Error(c, http.StatusNotFound, response.CodeNotFound, "问题不存在")
		return
	}

	userIdentity := ""
	if userClaimRaw, ok := c.Get("user"); ok {
		if userClaim, ok := userClaimRaw.(*helper.UserClaims); ok {
			userIdentity = userClaim.Identity
		}
	}
	if userIdentity == "" {
		response.Error(c, http.StatusUnauthorized, response.CodeUnauthorized, "invalid user token")
		return
	}

	idempotencyHeader := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	idemKey := BuildSubmitIdempotencyKey(userIdentity, problemID, idempotencyHeader)
	if idemKey != "" {
		if returnCachedIdempotency(c, idemKey) {
			return
		}
	}

	submitID := helper.GenerateUUID()
	if idemKey != "" {
		ok, err := models.RDB.SetNX(c.Request.Context(), idemKey+":lock", submitID, getIdempotencyTTL()).Result()
		if err == nil && !ok {
			if returnCachedIdempotency(c, idemKey) {
				return
			}
			response.Success(c, gin.H{"status": define.SubmitStatusPending, "inflight": true})
			return
		}
	}
	codePath, err := helper.CodeSave(code, submitID, codeType)
	if err != nil {
		if idemKey != "" {
			_ = models.RDB.Del(c.Request.Context(), idemKey+":lock").Err()
		}
		response.Error(c, http.StatusInternalServerError, response.CodeInternalError, "save code failed")
		return
	}

	task := judgequeue.SubmitTask{
		SubmitID:     submitID,
		ProblemID:    problemID,
		UserIdentity: userIdentity,
		CodeType:     codeType,
		CodePath:     codePath,
		Attempt:      1,
	}
	if config.GetBool("JUDGE_QUEUE_INCLUDE_CODE", false) {
		task.CodeBase64 = judgequeue.EncodeCode(code)
	}
	submit := &models.SubmitBasic{
		Identity:        submitID,
		ProblemIdentity: problemID,
		Path:            codePath,
		UserIdentity:    userIdentity,
		Type:            codeType,
		Status:          define.SubmitStatusPending,
	}
	if err := models.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(submit).Error; err != nil {
			return err
		}
		return outbox.CreateSubmitEvent(tx, task)
	}); err != nil {
		_ = os.RemoveAll(filepath.Dir(codePath))
		if idemKey != "" {
			_ = models.RDB.Del(c.Request.Context(), idemKey+":lock").Err()
		}
		response.Error(c, http.StatusInternalServerError, response.CodeDBError, "create submit record failed")
		return
	}
	if err := outbox.PublishByEventKey(c.Request.Context(), submitID); err != nil {
		logger.L.Error("publish outbox event failed", "request_id", c.GetString("request_id"), "submit_id", submitID, "error", err)
	}
	resp := gin.H{
		"submit_id": submit.Identity,
		"status":    define.SubmitStatusPending,
	}
	if idemKey != "" {
		cacheIdempotencyResult(c, idemKey, resp)
		_ = models.RDB.Del(c.Request.Context(), idemKey+":lock").Err()
	}
	response.Success(c, resp)
}

func buildPublicSubmitList(list []models.SubmitBasic) []publicSubmitListItem {
	items := make([]publicSubmitListItem, 0, len(list))
	for _, submit := range list {
		item := publicSubmitListItem{
			Identity:        submit.Identity,
			ProblemIdentity: submit.ProblemIdentity,
			UserIdentity:    submit.UserIdentity,
			Type:            submit.Type,
			Status:          submit.Status,
			Time:            submit.Time,
			Memory:          submit.Memory,
			CreatedAt:       submit.CreatedAt,
		}
		if submit.UserBasic != nil {
			item.User = &publicSubmitUser{
				Identity:    submit.UserBasic.Identity,
				Username:    submit.UserBasic.Username,
				Nickname:    submit.UserBasic.Nickname,
				SubmitCount: submit.UserBasic.SubmitCount,
				PassCount:   submit.UserBasic.PassCount,
			}
		}
		if submit.ProblemBasic != nil {
			item.Problem = &publicSubmitProblem{
				Identity:   submit.ProblemBasic.Identity,
				Title:      submit.ProblemBasic.Title,
				Author:     submit.ProblemBasic.Author,
				MaxRuntime: submit.ProblemBasic.MaxRuntime,
				MaxMemory:  submit.ProblemBasic.MaxMemory,
			}
		}
		items = append(items, item)
	}
	return items
}

func buildSubmitDetailsResponse(submit *models.SubmitBasic) submitDetailsResponse {
	resp := submitDetailsResponse{
		Identity:        submit.Identity,
		ProblemIdentity: submit.ProblemIdentity,
		UserIdentity:    submit.UserIdentity,
		Type:            submit.Type,
		Status:          submit.Status,
		Time:            submit.Time,
		Memory:          submit.Memory,
		CreatedAt:       submit.CreatedAt,
	}
	if submit.UserBasic != nil {
		resp.User = &publicSubmitUser{
			Identity:    submit.UserBasic.Identity,
			Username:    submit.UserBasic.Username,
			Nickname:    submit.UserBasic.Nickname,
			SubmitCount: submit.UserBasic.SubmitCount,
			PassCount:   submit.UserBasic.PassCount,
		}
	}
	if submit.ProblemBasic != nil {
		resp.Problem = &publicSubmitProblem{
			Identity:   submit.ProblemBasic.Identity,
			Title:      submit.ProblemBasic.Title,
			Author:     submit.ProblemBasic.Author,
			MaxRuntime: submit.ProblemBasic.MaxRuntime,
			MaxMemory:  submit.ProblemBasic.MaxMemory,
		}
	}
	return resp
}

func loadAuthorizedSubmit(c *gin.Context, identity string, withRelations bool) (*models.SubmitBasic, bool) {
	userClaimRaw, ok := c.Get("user")
	if !ok {
		response.Error(c, http.StatusUnauthorized, response.CodeUnauthorized, "invalid user claim")
		return nil, false
	}
	userClaim, ok := userClaimRaw.(*helper.UserClaims)
	if !ok || userClaim == nil {
		response.Error(c, http.StatusUnauthorized, response.CodeUnauthorized, "invalid user claim")
		return nil, false
	}

	tx := models.DB.Model(&models.SubmitBasic{}).Where("identity = ?", identity)
	if withRelations {
		tx = tx.
			Preload("ProblemBasic", func(db *gorm.DB) *gorm.DB { return db.Omit("content") }).
			Preload("UserBasic", func(db *gorm.DB) *gorm.DB { return db.Omit("password") })
	}

	submit := &models.SubmitBasic{}
	if err := tx.First(submit).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Error(c, http.StatusNotFound, response.CodeNotFound, "submit not found")
			return nil, false
		}
		response.Error(c, http.StatusInternalServerError, response.CodeDBError, "query submit details failed")
		return nil, false
	}
	if userClaim.Admin != 1 && submit.UserIdentity != userClaim.Identity {
		response.Error(c, http.StatusForbidden, response.CodeForbidden, "forbidden")
		return nil, false
	}
	return submit, true
}

func resolveSubmitCodePath(submit *models.SubmitBasic) (string, error) {
	baseDir, err := filepath.Abs(filepath.Join("code", submit.Identity))
	if err != nil {
		return "", err
	}
	expectedPath, err := filepath.Abs(filepath.Join(baseDir, submitSourceFileName(submit.Type)))
	if err != nil {
		return "", err
	}
	actualPath, err := filepath.Abs(submit.Path)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(actualPath, baseDir+string(os.PathSeparator)) && actualPath != expectedPath {
		return "", errors.New("path outside submit directory")
	}
	if actualPath != expectedPath {
		return "", errors.New("unexpected source file name")
	}
	return actualPath, nil
}

func submitSourceFileName(codeType int) string {
	switch codeType {
	case define.CodeTypeC:
		return "main.c"
	case define.CodeTypeCpp:
		return "main.cpp"
	case define.CodeTypeJava:
		return "Main.java"
	case define.CodeTypePython:
		return "main.py"
	case define.CodeTypeCSharp:
		return "Program.cs"
	case define.CodeTypePHP:
		return "main.php"
	case define.CodeTypeRust:
		return "main.rs"
	default:
		return "main.go"
	}
}

func BuildSubmitIdempotencyKey(userIdentity, problemID, idempotencyHeader string) string {
	userIdentity = strings.TrimSpace(userIdentity)
	problemID = strings.TrimSpace(problemID)
	idempotencyHeader = strings.TrimSpace(idempotencyHeader)
	if userIdentity == "" || problemID == "" || idempotencyHeader == "" {
		return ""
	}
	return "idem:submit:" + userIdentity + ":" + problemID + ":" + idempotencyHeader
}

func returnCachedIdempotency(c *gin.Context, idemKey string) bool {
	if idemKey == "" {
		return false
	}
	raw, err := models.RDB.Get(c.Request.Context(), idemKey+":result").Result()
	if err != nil || strings.TrimSpace(raw) == "" {
		return false
	}
	payload := map[string]interface{}{}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return false
	}
	response.Success(c, payload)
	return true
}

func cacheIdempotencyResult(c *gin.Context, idemKey string, payload gin.H) {
	b, err := json.Marshal(payload)
	if err != nil {
		return
	}
	_ = models.RDB.Set(c.Request.Context(), idemKey+":result", string(b), getIdempotencyTTL()).Err()
}

func getIdempotencyTTL() time.Duration {
	sec := config.GetInt("SUBMIT_IDEMPOTENCY_TTL_SEC", int(defaultIdempotencyTTL.Seconds()))
	if sec <= 0 {
		sec = int(defaultIdempotencyTTL.Seconds())
	}
	return time.Duration(sec) * time.Second
}
