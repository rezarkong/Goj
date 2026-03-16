package service

import (
	"gin_gorm_oj/internal/domain/define"
	"gin_gorm_oj/internal/platform/helper"
	"gin_gorm_oj/internal/domain/models"
	"gin_gorm_oj/internal/http/response"
	"strconv"

	"github.com/gin-gonic/gin"
)

// GetCategoryList
// @Tags 分类
// @Summary 分类列表
// @Param page query int false "page"
// @Param size query int false "size"
// @Param keyword query string false "keyword"
// @Success 200 {string} json "{"code":200, "data":""}"
// @Router /category/list [get]
func GetCategoryList(c *gin.Context) {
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
	keyword := c.Query("keyword")
	var count int64
	categories := []*models.CategoryBasic{}

	if err := models.DB.Model(&models.CategoryBasic{}).Where("name like ?", "%"+keyword+"%").Offset((page - 1) * size).Limit(size).Count(&count).Find(&categories).Error; err != nil {
		response.Error(c, 500, response.CodeDBError, "get category list failed")
		return
	}
	response.Success(c, gin.H{
		"list":  categories,
		"count": count,
		"page":  page,
		"size":  size,
	})
}

// CategoryCreate
// @Tags 管理员私有
// @Summary 创建分类
// @Param token header string true "token"
// @Param name formData string true "name"
// @Param parent_identity formData string false "parent_identity"
// @Success 200 {string} json "{"code":200,"data":""}"
// @Router /category/create [post]
func CategoryCreate(c *gin.Context) {
	name := c.PostForm("name")
	parentIdentity := c.PostForm("parent_identity")
	if name == "" {
		response.Error(c, 400, response.CodeInvalidParam, "name required")
		return
	}

	category := models.CategoryBasic{
		Name:           name,
		ParentIdentity: parentIdentity,
		Identity:       helper.GenerateUUID(),
	}
	if err := models.DB.Create(&category).Error; err != nil {
		response.Error(c, 500, response.CodeDBError, "create category failed")
		return
	}
	response.Success(c, category)
}

// CategoryUpdate
// @Tags 管理员私有
// @Summary 分类更新
// @Param token header string true "token"
// @Param identity query string true "identity"
// @Param name formData string true "name"
// @Param parent_id formData string false "parent_id"
// @Success 200 {string} json "{"code":200,"data":""}"
// @Router /category/update [put]
func CategoryUpdate(c *gin.Context) {
	identity := c.Query("identity")
	parentIdentity := c.PostForm("parent_identity")
	if parentIdentity == "" {
		parentIdentity = c.PostForm("parent_id")
	}
	name := c.PostForm("name")
	if identity == "" || name == "" {
		response.Error(c, 400, response.CodeInvalidParam, "identity and name are required")
		return
	}
	category := models.CategoryBasic{
		Identity:       identity,
		ParentIdentity: parentIdentity,
		Name:           name,
	}
	if err := models.DB.Model(&models.CategoryBasic{}).Where("identity = ?", identity).Updates(&category).Error; err != nil {
		response.Error(c, 500, response.CodeDBError, "update category failed")
		return
	}
	response.Success(c, category)
}

// CategoryDelete
// @Tags 管理员私有
// @Summary 分类删除
// @Param token header string true "token"
// @Param identity query string true "identity"
// @Success 200 {string} json "{"code":200, "data":""}"
// @Router /category/delete [delete]
func CategoryDelete(c *gin.Context) {
	identity := c.Query("identity")
	if identity == "" {
		response.Error(c, 400, response.CodeInvalidParam, "identity is required")
		return
	}

	var cnt int64
	if err := models.DB.Model(&models.ProblemCategory{}).Where("category_id = ?", identity).Count(&cnt).Error; err != nil {
		response.Error(c, 500, response.CodeDBError, "check category references failed")
		return
	}
	if cnt > 0 {
		response.Error(c, 409, response.CodeConflict, "分类内已有问题")
		return
	}
	if err := models.DB.Model(&models.CategoryBasic{}).Where("identity = ?", identity).Delete(&models.CategoryBasic{}).Error; err != nil {
		response.Error(c, 500, response.CodeDBError, "delete category failed")
		return
	}
	response.Success(c, gin.H{"identity": identity})
}
