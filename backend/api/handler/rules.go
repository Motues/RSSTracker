package handler

import (
	"net/http"
	"rss-tracker-backend/internal/database"
	"rss-tracker-backend/internal/service"
	"strings"

	"github.com/gin-gonic/gin"
)

type rulePayload struct {
	Name           *string `json:"name"`
	Enabled        *bool   `json:"enabled"`
	FeedID         *uint   `json:"feed_id"`
	Keyword        *string `json:"keyword"`
	Author         *string `json:"author"`
	MarkRead       *bool   `json:"mark_read"`
	Star           *bool   `json:"star"`
	Ignore         *bool   `json:"ignore"`
	HighlightLabel *string `json:"highlight_label"`
	HighlightColor *string `json:"highlight_color"`
	SortOrder      *int    `json:"sort_order"`
}

func validateRule(rule database.Rule) (string, string) {
	name := strings.TrimSpace(rule.Name)
	if name == "" || len([]rune(name)) > 80 {
		return "规则名称不能为空且不超过 80 个字符", "api.errors.ruleNameInvalid"
	}
	if len([]rune(strings.TrimSpace(rule.Keyword))) > 200 {
		return "关键词不能超过 200 个字符", "api.errors.ruleKeywordTooLong"
	}
	if len([]rune(strings.TrimSpace(rule.Author))) > 100 {
		return "作者不能超过 100 个字符", "api.errors.ruleAuthorTooLong"
	}
	if len([]rune(strings.TrimSpace(rule.HighlightLabel))) > 40 {
		return "高亮标签不能超过 40 个字符", "api.errors.ruleHighlightTooLong"
	}
	if !service.IsValidHighlightColor(rule.HighlightColor) {
		return "高亮颜色不合法", "api.errors.ruleHighlightColorInvalid"
	}
	hasCondition := strings.TrimSpace(rule.Keyword) != "" || strings.TrimSpace(rule.Author) != ""
	if !hasCondition {
		return "至少填写关键词或作者条件", "api.errors.ruleConditionRequired"
	}
	highlight := strings.TrimSpace(rule.HighlightLabel) != ""
	if !rule.MarkRead && !rule.Star && !rule.Ignore && !highlight {
		return "至少选择一个执行动作", "api.errors.ruleActionRequired"
	}
	if rule.HighlightColor != "" && !highlight {
		return "设置高亮颜色时需要填写高亮标签", "api.errors.ruleHighlightLabelRequired"
	}
	return "", ""
}

func (h *Handler) GetRules(c *gin.Context) {
	var rules []database.Rule
	if err := h.DB.Order("sort_order asc").Order("id asc").Find(&rules).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取规则失败", "api.errors.readRulesFailed", nil)
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": rules})
}

func (h *Handler) CreateRule(c *gin.Context) {
	var payload rulePayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		fail(c, http.StatusBadRequest, "请求格式不正确", "api.errors.invalidRequest", nil)
		return
	}
	rule := database.Rule{Enabled: true}
	applyRulePayload(&rule, payload)
	rule.Name = strings.TrimSpace(rule.Name)
	rule.Keyword = strings.TrimSpace(rule.Keyword)
	rule.Author = strings.TrimSpace(rule.Author)
	rule.HighlightLabel = strings.TrimSpace(rule.HighlightLabel)
	rule.HighlightColor = strings.TrimSpace(rule.HighlightColor)
	if rule.HighlightLabel != "" && rule.HighlightColor == "" {
		rule.HighlightColor = "amber"
	}
	if rule.FeedID != nil && !h.feedExists(*rule.FeedID) {
		fail(c, http.StatusBadRequest, "订阅不存在", "api.errors.feedNotFound", nil)
		return
	}
	if msg, key := validateRule(rule); key != "" {
		fail(c, http.StatusBadRequest, msg, key, nil)
		return
	}
	if err := h.DB.Create(&rule).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存规则失败", "api.errors.saveRuleFailed", nil)
		return
	}
	c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "规则已创建", "data": rule}, "api.rule.created", nil))
}

func (h *Handler) UpdateRule(c *gin.Context) {
	id, ok := pathUint(c, "id")
	if !ok {
		fail(c, http.StatusBadRequest, "规则 ID 不合法", "api.errors.ruleIdInvalid", nil)
		return
	}
	var rule database.Rule
	if err := h.DB.First(&rule, id).Error; err != nil {
		fail(c, http.StatusNotFound, "规则不存在", "api.errors.ruleNotFound", nil)
		return
	}
	var payload rulePayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		fail(c, http.StatusBadRequest, "请求格式不正确", "api.errors.invalidRequest", nil)
		return
	}
	applyRulePayload(&rule, payload)
	rule.Name = strings.TrimSpace(rule.Name)
	rule.Keyword = strings.TrimSpace(rule.Keyword)
	rule.Author = strings.TrimSpace(rule.Author)
	rule.HighlightLabel = strings.TrimSpace(rule.HighlightLabel)
	rule.HighlightColor = strings.TrimSpace(rule.HighlightColor)
	if rule.HighlightLabel != "" && rule.HighlightColor == "" {
		rule.HighlightColor = "amber"
	}
	if rule.FeedID != nil && !h.feedExists(*rule.FeedID) {
		fail(c, http.StatusBadRequest, "订阅不存在", "api.errors.feedNotFound", nil)
		return
	}
	if msg, key := validateRule(rule); key != "" {
		fail(c, http.StatusBadRequest, msg, key, nil)
		return
	}
	if err := h.DB.Save(&rule).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存规则失败", "api.errors.saveRuleFailed", nil)
		return
	}
	c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "规则已保存", "data": rule}, "api.rule.updated", nil))
}

func (h *Handler) DeleteRule(c *gin.Context) {
	id, ok := pathUint(c, "id")
	if !ok {
		fail(c, http.StatusBadRequest, "规则 ID 不合法", "api.errors.ruleIdInvalid", nil)
		return
	}
	var count int64
	h.DB.Model(&database.Rule{}).Where("id = ?", id).Count(&count)
	if count == 0 {
		fail(c, http.StatusNotFound, "规则不存在", "api.errors.ruleNotFound", nil)
		return
	}
	if err := service.DeleteRuleAndClearEffects(h.DB, id); err != nil {
		fail(c, http.StatusInternalServerError, "删除规则失败", "api.errors.deleteRuleFailed", nil)
		return
	}
	c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "规则已删除"}, "api.rule.deleted", nil))
}

func (h *Handler) ApplyRule(c *gin.Context) {
	id, ok := pathUint(c, "id")
	if !ok {
		fail(c, http.StatusBadRequest, "规则 ID 不合法", "api.errors.ruleIdInvalid", nil)
		return
	}
	var rule database.Rule
	if err := h.DB.First(&rule, id).Error; err != nil {
		fail(c, http.StatusNotFound, "规则不存在", "api.errors.ruleNotFound", nil)
		return
	}
	rule.Enabled = true
	affected, err := service.ApplyRuleToExistingArticles(h.DB, rule)
	if err != nil {
		fail(c, http.StatusInternalServerError, "应用规则失败: "+err.Error(), "api.errors.applyRuleFailed", map[string]any{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, withMessage(gin.H{
		"code":    200,
		"message": "规则已应用到已有文章",
		"data":    gin.H{"affected": affected},
	}, "api.rule.applied", map[string]any{"count": affected}))
}

func applyRulePayload(rule *database.Rule, payload rulePayload) {
	if payload.Name != nil {
		rule.Name = *payload.Name
	}
	if payload.Enabled != nil {
		rule.Enabled = *payload.Enabled
	}
	if payload.FeedID != nil {
		if *payload.FeedID == 0 {
			rule.FeedID = nil
		} else {
			v := *payload.FeedID
			rule.FeedID = &v
		}
	}
	if payload.Keyword != nil {
		rule.Keyword = *payload.Keyword
	}
	if payload.Author != nil {
		rule.Author = *payload.Author
	}
	if payload.MarkRead != nil {
		rule.MarkRead = *payload.MarkRead
	}
	if payload.Star != nil {
		rule.Star = *payload.Star
	}
	if payload.Ignore != nil {
		rule.Ignore = *payload.Ignore
	}
	if payload.HighlightLabel != nil {
		rule.HighlightLabel = *payload.HighlightLabel
	}
	if payload.HighlightColor != nil {
		rule.HighlightColor = *payload.HighlightColor
	}
	if payload.SortOrder != nil {
		rule.SortOrder = *payload.SortOrder
	}
}
