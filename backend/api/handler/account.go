package handler

import (
	"net/http"

	"rss-tracker-backend/internal/apperr"
	"rss-tracker-backend/utils"

	"github.com/gin-gonic/gin"
)

// GetAccount 读取当前管理员用户名与是否仍在使用默认凭据。
func (h *Handler) GetAccount(c *gin.Context) {
	if h.Account == nil {
		fail(c, http.StatusInternalServerError, "账号存储不可用", "api.errors.accountUnavailable", nil)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"code": 200,
		"data": gin.H{
			"username":                  h.Account.Username(),
			"using_default_credentials": h.Account.UsingDefaultCredentials(),
		},
	})
}

// UpdateAccount 校验当前密码后修改用户名和/或密码。
func (h *Handler) UpdateAccount(c *gin.Context) {
	var req struct {
		CurrentPassword string  `json:"current_password"`
		Username        *string `json:"username"`
		NewPassword     string  `json:"new_password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求格式不正确", "api.errors.invalidRequest", nil)
		return
	}
	if h.Account == nil {
		fail(c, http.StatusInternalServerError, "账号存储不可用", "api.errors.accountUnavailable", nil)
		return
	}

	username, usingDefault, err := h.Account.Update(req.CurrentPassword, req.Username, req.NewPassword)
	if err != nil {
		status := http.StatusBadRequest
		if key, _, ok := apperr.Details(err); ok && (key == "api.errors.saveAccountFailed" || key == "api.errors.accountUnavailable") {
			status = http.StatusInternalServerError
			utils.Errorf("[Account] 保存账号失败: %v", err)
		}
		failErr(c, status, err.Error(), "api.errors.saveAccountFailed", err)
		return
	}

	// 凭据变更后旧 Token 失效；给当前会话签发一个新 Token，避免用户立即被登出
	token, tokenErr := utils.GenerateToken(username, h.Config.JWTSecret, h.Account.TokenVersion())
	if tokenErr != nil {
		utils.Errorf("[Account] 生成新 Token 失败: %v", tokenErr)
	}
	data := gin.H{
		"username":                  username,
		"using_default_credentials": usingDefault,
	}
	if tokenErr == nil {
		data["token"] = token
	}

	utils.Infof("[Account] 账号已更新，当前用户=%s", username)
	c.JSON(http.StatusOK, withMessage(gin.H{
		"code":    200,
		"message": "账号已更新",
		"data":    data,
	}, "api.account.updated", nil))
}

// LogoutAll 递增会话版本号，使所有已签发的 Token（含当前设备）立即失效。
func (h *Handler) LogoutAll(c *gin.Context) {
	if h.Account == nil {
		fail(c, http.StatusInternalServerError, "账号存储不可用", "api.errors.accountUnavailable", nil)
		return
	}
	if err := h.Account.InvalidateTokens(); err != nil {
		utils.Errorf("[Account] 退出所有设备失败: %v", err)
		failErr(c, http.StatusInternalServerError, err.Error(), "api.errors.saveAccountFailed", err)
		return
	}
	utils.Infof("[Account] 已退出所有设备（会话版本已递增）")
	c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "已退出所有设备"}, "api.account.loggedOutAll", nil))
}
