package service

import (
	"encoding/json"
	"errors"
	"gin_gorm_oj/internal/domain/define"
	"gin_gorm_oj/internal/domain/models"
	"gin_gorm_oj/internal/http/response"
	"gin_gorm_oj/internal/platform/helper"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type publicProblemDetails struct {
	Identity          string                    `json:"identity"`
	CreatedAt         time.Time                 `json:"created_at"`
	UpdatedAt         time.Time                 `json:"updated_at"`
	DeletedAt         gorm.DeletedAt            `json:"deleted_at"`
	ProblemCategories []*models.ProblemCategory `json:"problem_categories,omitempty"`
	Title             string                    `json:"title"`
	Author            string                    `json:"author"`
	Content           string                    `json:"content"`
	TryNumber         int                       `json:"try_num"`
	PassNumber        int                       `json:"pass_num"`
	MaxRuntime        int                       `json:"max_runtime"`
	MaxMemory         int                       `json:"max_memory"`
}

// GetProblemList
// @Tags 问题
// @Summary 问题列表
// @Param page query int false "page"
// @Param size query int false "size"
// @Param keyword query string false "keyword"
// @Param category_identity query string false "category_identity"
// @Success 200 {string} json "{"code":200,"data":""}"
// @Router /problem/list [get]
func GetProblemList(c *gin.Context) {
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
	offset := (page - 1) * size
	keyword := c.Query("keyword")
	category := c.Query("category_identity")
	cursorRaw := strings.TrimSpace(c.Query("cursor"))

	list := make([]*models.ProblemBasic, 0)
	tx := models.GetProblemList(keyword, category)
	if cursorRaw != "" {
		cursor, err := parseListCursor(cursorRaw)
		if err != nil {
			response.Error(c, 400, response.CodeInvalidParam, "invalid cursor")
			return
		}
		tx = tx.Where(
			"(problem_basic.created_at < ?) OR (problem_basic.created_at = ? AND problem_basic.identity < ?)",
			cursor.CreatedAt, cursor.CreatedAt, cursor.Identity,
		)
		if err := tx.Limit(size + 1).Find(&list).Error; err != nil {
			response.Error(c, 500, response.CodeDBError, "query problem list failed")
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
			"list":        list,
			"size":        size,
			"has_more":    hasMore,
			"next_cursor": nextCursor,
		})
		return
	}

	var count int64
	if err := tx.Count(&count).Offset(offset).Limit(size).Find(&list).Error; err != nil {
		response.Error(c, 500, response.CodeDBError, "query problem list failed")
		return
	}
	response.Success(c, gin.H{
		"list":  list,
		"count": count,
		"page":  page,
		"size":  size,
	})
}

// GetProblemDetails
// @Tags 问题
// @Summary 问题详情
// @Param identity query string false "问题id"
// @Success 200 {string} json "{"code":200,"data":""}"
// @Router /problem/details [get]
func GetProblemDetails(c *gin.Context) {
	identity := c.Query("identity")
	if identity == "" {
		response.Error(c, 400, response.CodeInvalidParam, "问题id不能为空")
		return
	}
	data := models.ProblemBasic{}
	if err := models.DB.Where("identity = ?", identity).Preload("ProblemCategories.CategoryBasic").First(&data).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Error(c, 404, response.CodeNotFound, "未找到相关问题")
			return
		}
		response.Error(c, 500, response.CodeDBError, "query problem details failed")
		return
	}
	response.Success(c, publicProblemDetails{
		Identity:          data.Identity,
		CreatedAt:         data.CreatedAt,
		UpdatedAt:         data.UpdatedAt,
		DeletedAt:         data.DeletedAt,
		ProblemCategories: data.ProblemCategories,
		Title:             data.Title,
		Author:            data.Author,
		Content:           data.Content,
		TryNumber:         data.TryNumber,
		PassNumber:        data.PassNumber,
		MaxRuntime:        data.MaxRuntime,
		MaxMemory:         data.MaxMemory,
	})
}

// ProblemCreate
// @Tags 管理员私有
// @Summary 问题创建
// @Param token header string true "token"
// @Param title formData string true "title"
// @Param content formData string true "content"
// @Param author formData string false "author"
// @Param max_runtime formData int false "max_runtime"
// @Param max_memory formData int false "max_memory"
// @Param category_ids formData []string false "category_ids" collectionFormat(multi)
// @Param test_cases formData []string true "test_cases" collectionFormat(multi)
// @Success 200 {string} json "{"code":200,"data":""}"
// @Router /problem/create [post]
func ProblemCreate(c *gin.Context) {
	title := c.PostForm("title")
	content := c.PostForm("content")
	author := c.DefaultPostForm("author", "admin")
	maxRuntime, _ := strconv.Atoi(c.DefaultPostForm("max_runtime", define.DefaultRuntime))
	maxMemory, _ := strconv.Atoi(c.DefaultPostForm("max_memory", define.DefaultMemory))
	categoryIDs := c.PostFormArray("category_ids")
	rawTestCases := c.PostFormArray("test_cases")

	if title == "" || content == "" || len(rawTestCases) == 0 {
		response.Error(c, 400, response.CodeInvalidParam, "参数不能为空")
		return
	}

	identity := helper.GenerateUUID()
	testCases, err := parseTestCases(rawTestCases, identity)
	if err != nil {
		response.Error(c, 400, response.CodeInvalidParam, "非法测试用例格式")
		return
	}

	problem := models.ProblemBasic{
		Identity:   identity,
		Title:      title,
		Content:    content,
		Author:     author,
		MaxRuntime: maxRuntime,
		MaxMemory:  maxMemory,
		TestCases:  testCases,
	}
	for _, categoryID := range categoryIDs {
		problem.ProblemCategories = append(problem.ProblemCategories, &models.ProblemCategory{
			CategoryId: categoryID,
			ProblemId:  identity,
		})
	}

	if err := models.DB.Create(&problem).Error; err != nil {
		response.Error(c, 500, response.CodeDBError, "create problem failed")
		return
	}
	response.Success(c, problem)
}

// ProblemUpdate
// @Tags 管理员私有
// @Summary 问题修改
// @Param identity query string true "identity"
// @Param title formData string true "title"
// @Param content formData string true "content"
// @Param author formData string true "author"
// @Param max_runtime formData string false "max_runtime"
// @Param max_memory formData string false "max_memory"
// @Param category_ids formData []string false "category_ids"
// @Param test_cases formData []string false "test_cases"
// @Success 200 {string} json "{"code":200,"data":""}"
// @Router /problem/update [put]
func ProblemUpdate(c *gin.Context) {
	identity := c.Query("identity")
	if identity == "" {
		response.Error(c, 400, response.CodeInvalidParam, "identity不能为空")
		return
	}
	title := c.PostForm("title")
	content := c.PostForm("content")
	author := c.PostForm("author")
	maxRuntime, _ := strconv.Atoi(c.DefaultPostForm("max_runtime", define.DefaultRuntime))
	maxMemory, _ := strconv.Atoi(c.DefaultPostForm("max_memory", define.DefaultMemory))
	categoryIDs := c.PostFormArray("category_ids")
	rawTestCases := c.PostFormArray("test_cases")

	if title == "" || content == "" || author == "" {
		response.Error(c, 400, response.CodeInvalidParam, "title/content/author不能为空")
		return
	}

	testCases := make([]*models.TestCase, 0, len(rawTestCases))
	if len(rawTestCases) > 0 {
		var err error
		testCases, err = parseTestCases(rawTestCases, identity)
		if err != nil {
			response.Error(c, 400, response.CodeInvalidParam, "非法测试用例格式")
			return
		}
	}

	err := models.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.ProblemBasic{}).Where("identity = ?", identity).Updates(map[string]interface{}{
			"title":       title,
			"content":     content,
			"author":      author,
			"max_runtime": maxRuntime,
			"max_memory":  maxMemory,
		}).Error; err != nil {
			return err
		}

		if err := tx.Where("problem_id = ?", identity).Delete(&models.ProblemCategory{}).Error; err != nil {
			return err
		}
		if err := tx.Where("problem_id = ?", identity).Delete(&models.TestCase{}).Error; err != nil {
			return err
		}

		if len(categoryIDs) > 0 {
			problemCategories := make([]*models.ProblemCategory, 0, len(categoryIDs))
			for _, categoryID := range categoryIDs {
				problemCategories = append(problemCategories, &models.ProblemCategory{ProblemId: identity, CategoryId: categoryID})
			}
			if err := tx.Create(&problemCategories).Error; err != nil {
				return err
			}
		}

		if len(testCases) > 0 {
			if err := tx.Create(&testCases).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		response.Error(c, 500, response.CodeDBError, "update problem failed")
		return
	}
	response.Success(c, gin.H{"identity": identity})
}

func parseTestCases(raw []string, problemIdentity string) ([]*models.TestCase, error) {
	testCases := make([]*models.TestCase, 0, len(raw))
	for _, tc := range raw {
		testMap := make(map[string]string)
		if err := json.Unmarshal([]byte(tc), &testMap); err != nil {
			return nil, err
		}
		testCases = append(testCases, &models.TestCase{
			Identity:        helper.GenerateUUID(),
			ProblemIdentity: problemIdentity,
			Input:           testMap["input"],
			Output:          testMap["output"],
		})
	}
	return testCases, nil
}
