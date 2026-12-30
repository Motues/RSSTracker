package handler

import (
	"errors"
	"net/http"
	"rss-tracker-backend/internal/database"
	"rss-tracker-backend/internal/service"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type articleBatchPayload struct {
	Action string `json:"action"`
	IDs    []uint `json:"ids"`
}

func uniqueUintIDs(ids []uint) []uint {
	seen := make(map[uint]bool, len(ids))
	out := make([]uint, 0, len(ids))
	for _, id := range ids {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// BatchArticles 批量标记已读/未读/收藏/取消收藏，返回可用于撤销的令牌。
func (h *Handler) BatchArticles(c *gin.Context) {
	var payload articleBatchPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		fail(c, http.StatusBadRequest, "请求格式不正确", "api.errors.invalidRequest", nil)
		return
	}
	action := strings.TrimSpace(payload.Action)
	ids := uniqueUintIDs(payload.IDs)
	if len(ids) == 0 {
		fail(c, http.StatusBadRequest, "请选择要操作的文章", "api.errors.articleIdsRequired", nil)
		return
	}
	if len(ids) > 2000 {
		ids = ids[:2000]
	}

	var field string
	var target bool
	var undoValue bool
	switch action {
	case "mark_read":
		field, target, undoValue = "is_read", true, false
	case "mark_unread":
		field, target, undoValue = "is_read", false, true
	case "star":
		field, target, undoValue = "is_starred", true, false
	case "unstar":
		field, target, undoValue = "is_starred", false, true
	default:
		fail(c, http.StatusBadRequest, "批量操作类型不合法", "api.errors.invalidBatchAction", nil)
		return
	}

	var articles []database.Article
	if err := h.DB.Where("id IN ?", ids).Find(&articles).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取文章失败", "api.errors.queryArticlesFailed", nil)
		return
	}
	affectedIDs := make([]uint, 0, len(articles))
	for _, a := range articles {
		if field == "is_read" {
			if a.IsRead == target {
				continue
			}
		} else if a.IsStarred == target {
			continue
		}
		affectedIDs = append(affectedIDs, a.ID)
	}
	if len(affectedIDs) == 0 {
		c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "没有需要更新的文章", "data": gin.H{"affected": 0, "undo_token": ""}}, "api.article.noneUpdated", nil))
		return
	}

	if err := h.DB.Transaction(func(tx *gorm.DB) error {
		return tx.Model(&database.Article{}).Where("id IN ?", affectedIDs).Update(field, target).Error
	}); err != nil {
		fail(c, http.StatusInternalServerError, "操作失败", "api.errors.operationFailed", nil)
		return
	}
	if field == "is_read" {
		if err := service.RecalibrateUnreadCounts(h.DB); err != nil {
			fail(c, http.StatusInternalServerError, "操作失败", "api.errors.operationFailed", nil)
			return
		}
	}
	token := service.CreateArticleUndo(field, undoValue, affectedIDs)
	message := "批量操作已应用"
	key := "api.article.batchUpdated"
	if field == "is_read" && target {
		message = "已标记为已读"
		key = "api.article.markedRead"
	} else if field == "is_read" && !target {
		message = "已标记为未读"
		key = "api.article.markedUnread"
	} else if target {
		message = "已收藏"
		key = "api.article.starred"
	} else {
		message = "已取消收藏"
		key = "api.article.unstarred"
	}
	c.JSON(http.StatusOK, withMessage(gin.H{
		"code":    200,
		"message": message,
		"data": gin.H{
			"affected":        len(affectedIDs),
			"undo_token":      token,
			"undo_expires_in": service.UndoTTLSeconds(),
		},
	}, key, map[string]any{"count": len(affectedIDs)}))
}

// MarkAboveRead 将当前筛选与排序下「此篇及以上」的未读文章标记为已读。
func (h *Handler) MarkAboveRead(c *gin.Context) {
	var payload struct {
		ArticleID uint `json:"article_id"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil || payload.ArticleID == 0 {
		fail(c, http.StatusBadRequest, "文章 ID 不合法", "api.errors.articleIdInvalid", nil)
		return
	}
	var target struct {
		ID          uint
		PubDateText string `gorm:"column:pub_date_text"`
	}
	if err := h.DB.Raw("SELECT id, CAST(pub_date AS TEXT) AS pub_date_text FROM articles WHERE id = ?", payload.ArticleID).Scan(&target).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取文章失败", "api.errors.queryArticlesFailed", nil)
		return
	}
	if target.ID == 0 {
		fail(c, http.StatusNotFound, "文章不存在", "api.errors.articleNotFound", nil)
		return
	}
	sortOrder := "desc"
	if strings.EqualFold(c.Query("sort"), "asc") {
		sortOrder = "asc"
	}
	scope, scopeErr := h.articleScope(c)
	if scopeErr != nil {
		failErr(c, http.StatusBadRequest, scopeErr.Error(), "api.errors.invalidSearchQuery", scopeErr)
		return
	}
	var ids []uint
	query := h.DB.Model(&database.Article{}).Scopes(scope).Where("is_read = ?", false)
	if sortOrder == "asc" {
		query = query.Where("(pub_date, id) <= (?, ?)", target.PubDateText, target.ID)
	} else {
		query = query.Where("(pub_date, id) >= (?, ?)", target.PubDateText, target.ID)
	}
	if err := query.Order("id asc").Pluck("id", &ids).Error; err != nil {
		fail(c, http.StatusInternalServerError, "查询文章失败", "api.errors.queryArticlesFailed", nil)
		return
	}
	if len(ids) == 0 {
		c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "没有需要标记的文章", "data": gin.H{"affected": 0, "undo_token": ""}}, "api.article.noneToMark", nil))
		return
	}
	if err := h.DB.Transaction(func(tx *gorm.DB) error {
		return tx.Model(&database.Article{}).Where("id IN ?", ids).Update("is_read", true).Error
	}); err != nil {
		fail(c, http.StatusInternalServerError, "操作失败", "api.errors.operationFailed", nil)
		return
	}
	if err := service.RecalibrateUnreadCounts(h.DB); err != nil {
		fail(c, http.StatusInternalServerError, "操作失败", "api.errors.operationFailed", nil)
		return
	}
	token := service.CreateArticleUndo("is_read", false, ids)
	c.JSON(http.StatusOK, withMessage(gin.H{
		"code":    200,
		"message": "已标记为已读",
		"data": gin.H{
			"affected":        len(ids),
			"undo_token":      token,
			"undo_expires_in": service.UndoTTLSeconds(),
		},
	}, "api.article.markedRead", map[string]any{"count": len(ids)}))
}

// UndoArticles 在有效期内撤销一次批量文章操作。
func (h *Handler) UndoArticles(c *gin.Context) {
	var payload struct {
		Token string `json:"token"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil || strings.TrimSpace(payload.Token) == "" {
		fail(c, http.StatusBadRequest, "撤销令牌不合法", "api.errors.invalidUndoToken", nil)
		return
	}
	affected, err := service.ConsumeArticleUndo(h.DB, strings.TrimSpace(payload.Token))
	if err != nil {
		if errors.Is(err, service.ErrUndoExpired) {
			fail(c, http.StatusGone, "撤销已过期或已被使用", "api.errors.undoExpired", nil)
			return
		}
		fail(c, http.StatusInternalServerError, "撤销失败", "api.errors.operationFailed", nil)
		return
	}
	c.JSON(http.StatusOK, withMessage(gin.H{
		"code":    200,
		"message": "已撤销",
		"data":    gin.H{"affected": affected},
	}, "api.article.undone", map[string]any{"count": affected}))
}
