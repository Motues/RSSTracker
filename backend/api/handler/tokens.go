package handler

import (
	"net/http"
	"rss-tracker-backend/internal/database"
	"rss-tracker-backend/internal/service"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type apiTokenDTO struct {
	ID         uint       `json:"id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"`
	Scope      string     `json:"scope"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

func tokenDTO(token database.APIToken) apiTokenDTO {
	return apiTokenDTO{
		ID:         token.ID,
		Name:       token.Name,
		Prefix:     token.Prefix,
		Scope:      token.Scope,
		CreatedAt:  token.CreatedAt,
		LastUsedAt: token.LastUsedAt,
	}
}

// GetAPITokens 列出所有 API 令牌（不返回明文/哈希）。
func (h *Handler) GetAPITokens(c *gin.Context) {
	var tokens []database.APIToken
	if err := h.DB.Order("id desc").Find(&tokens).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取令牌失败", "api.errors.readTokensFailed", nil)
		return
	}
	result := make([]apiTokenDTO, 0, len(tokens))
	for _, token := range tokens {
		result = append(result, tokenDTO(token))
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": result})
}

// CreateAPIToken 创建 API 令牌，明文只在创建响应中返回一次。
func (h *Handler) CreateAPIToken(c *gin.Context) {
	var payload struct {
		Name  string `json:"name"`
		Scope string `json:"scope"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil {
		fail(c, http.StatusBadRequest, "请求格式不正确", "api.errors.invalidRequest", nil)
		return
	}
	name := strings.TrimSpace(payload.Name)
	scope := strings.ToLower(strings.TrimSpace(payload.Scope))
	if name == "" || len([]rune(name)) > 60 {
		fail(c, http.StatusBadRequest, "令牌名称不能为空且不超过 60 个字符", "api.errors.tokenNameInvalid", nil)
		return
	}
	if !service.IsValidAPITokenScope(scope) {
		fail(c, http.StatusBadRequest, "令牌权限不合法", "api.errors.tokenScopeInvalid", nil)
		return
	}
	plain, prefix, hash, err := service.GenerateAPIToken()
	if err != nil {
		fail(c, http.StatusInternalServerError, "生成令牌失败", "api.errors.createTokenFailed", nil)
		return
	}
	token := database.APIToken{Name: name, TokenHash: hash, Prefix: prefix, Scope: scope}
	if err := h.DB.Create(&token).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存令牌失败", "api.errors.createTokenFailed", nil)
		return
	}
	data := gin.H{
		"id":         token.ID,
		"name":       token.Name,
		"prefix":     token.Prefix,
		"scope":      token.Scope,
		"created_at": token.CreatedAt,
		"token":      plain,
	}
	c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "令牌已创建，请立即保存明文（仅显示一次）", "data": data}, "api.token.created", nil))
}

// DeleteAPIToken 吊销/删除 API 令牌。
func (h *Handler) DeleteAPIToken(c *gin.Context) {
	id, ok := pathUint(c, "id")
	if !ok {
		fail(c, http.StatusBadRequest, "令牌 ID 不合法", "api.errors.tokenIdInvalid", nil)
		return
	}
	res := h.DB.Delete(&database.APIToken{}, id)
	if res.Error != nil {
		fail(c, http.StatusInternalServerError, "删除令牌失败", "api.errors.deleteTokenFailed", nil)
		return
	}
	if res.RowsAffected == 0 {
		fail(c, http.StatusNotFound, "令牌不存在", "api.errors.tokenNotFound", nil)
		return
	}
	c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "令牌已删除"}, "api.token.deleted", nil))
}
