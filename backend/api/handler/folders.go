package handler

import (
	"net/http"
	"rss-tracker-backend/internal/database"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// folderDTO 分组及其统计信息
type folderDTO struct {
	ID          uint   `json:"id"`
	Name        string `json:"name"`
	SortOrder   int    `json:"sort_order"`
	FeedCount   int    `json:"feed_count"`
	UnreadCount int    `json:"unread_count"`
}

func (h *Handler) folderExists(id uint) bool {
	var count int64
	h.DB.Model(&database.Folder{}).Where("id = ?", id).Count(&count)
	return count > 0
}

func (h *Handler) GetFolders(c *gin.Context) {
	result, err := h.folderList()
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取分组失败", "api.errors.readFoldersFailed", nil)
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": result})
}

// folderList 读取分组及其统计信息
func (h *Handler) folderList() ([]folderDTO, error) {
	var folders []database.Folder
	if err := h.DB.Order("sort_order asc").Order("id asc").Find(&folders).Error; err != nil {
		return nil, err
	}

	var stats []struct {
		FolderID    uint
		FeedCount   int
		UnreadCount int
	}
	if err := h.DB.Model(&database.Feed{}).
		Select(`folder_id,
			COUNT(*) as feed_count,
			SUM(CASE WHEN unread_count > 0 THEN unread_count ELSE 0 END) as unread_count`).
		Where("folder_id IS NOT NULL").
		Group("folder_id").Scan(&stats).Error; err != nil {
		return nil, err
	}

	statMap := make(map[uint]int, len(stats))
	for i, s := range stats {
		statMap[s.FolderID] = i
	}

	result := make([]folderDTO, 0, len(folders))
	for _, f := range folders {
		dto := folderDTO{ID: f.ID, Name: f.Name, SortOrder: f.SortOrder}
		if idx, ok := statMap[f.ID]; ok {
			dto.FeedCount = stats[idx].FeedCount
			dto.UnreadCount = stats[idx].UnreadCount
		}
		result = append(result, dto)
	}

	return result, nil
}

func (h *Handler) CreateFolder(c *gin.Context) {
	var json struct {
		Name string `json:"name"`
	}
	if err := c.ShouldBindJSON(&json); err != nil {
		fail(c, http.StatusBadRequest, "请填写分组名称", "api.errors.folderNameRequired", nil)
		return
	}

	name := strings.TrimSpace(json.Name)
	if name == "" {
		fail(c, http.StatusBadRequest, "请填写分组名称", "api.errors.folderNameRequired", nil)
		return
	}
	if len([]rune(name)) > 60 {
		fail(c, http.StatusBadRequest, "分组名称过长", "api.errors.folderNameTooLong", nil)
		return
	}

	var count int64
	h.DB.Model(&database.Folder{}).Where("name = ?", name).Count(&count)
	if count > 0 {
		fail(c, http.StatusBadRequest, "同名分组已存在", "api.errors.folderNameExists", nil)
		return
	}

	var maxOrder int
	h.DB.Model(&database.Folder{}).Select("COALESCE(MAX(sort_order), 0)").Scan(&maxOrder)

	folder := database.Folder{Name: name, SortOrder: maxOrder + 1}
	if err := h.DB.Create(&folder).Error; err != nil {
		fail(c, http.StatusInternalServerError, "创建分组失败", "api.errors.createFolderFailed", nil)
		return
	}

	c.JSON(http.StatusOK, withMessage(gin.H{
		"code":    200,
		"message": "分组已创建",
		"data":    folderDTO{ID: folder.ID, Name: folder.Name, SortOrder: folder.SortOrder},
	}, "api.folder.created", nil))
}

func (h *Handler) UpdateFolder(c *gin.Context) {
	id, ok := pathUint(c, "id")
	if !ok {
		fail(c, http.StatusBadRequest, "分组 ID 不合法", "api.errors.folderIdInvalid", nil)
		return
	}

	var json struct {
		Name      *string `json:"name"`
		SortOrder *int    `json:"sort_order"`
	}
	if err := c.ShouldBindJSON(&json); err != nil {
		fail(c, http.StatusBadRequest, "请求格式不正确", "api.errors.invalidRequest", nil)
		return
	}

	var folder database.Folder
	if err := h.DB.First(&folder, id).Error; err != nil {
		fail(c, http.StatusNotFound, "分组不存在", "api.errors.folderNotFound", nil)
		return
	}

	updates := map[string]interface{}{}
	if json.Name != nil {
		name := strings.TrimSpace(*json.Name)
		if name == "" {
			fail(c, http.StatusBadRequest, "请填写分组名称", "api.errors.folderNameRequired", nil)
			return
		}
		if len([]rune(name)) > 60 {
			fail(c, http.StatusBadRequest, "分组名称过长", "api.errors.folderNameTooLong", nil)
			return
		}
		var count int64
		h.DB.Model(&database.Folder{}).Where("name = ? AND id != ?", name, id).Count(&count)
		if count > 0 {
			fail(c, http.StatusBadRequest, "同名分组已存在", "api.errors.folderNameExists", nil)
			return
		}
		updates["name"] = name
	}
	if json.SortOrder != nil {
		updates["sort_order"] = *json.SortOrder
	}

	if len(updates) > 0 {
		if err := h.DB.Model(&folder).Updates(updates).Error; err != nil {
			fail(c, http.StatusInternalServerError, "保存失败", "api.errors.saveFailed", nil)
			return
		}
	}

	c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "保存成功"}, "api.folder.updated", nil))
}

// DeleteFolder 删除分组。默认把其中的订阅移出到未分组，with_feeds=true 时连同订阅一起删除。
func (h *Handler) DeleteFolder(c *gin.Context) {
	id, ok := pathUint(c, "id")
	if !ok {
		fail(c, http.StatusBadRequest, "分组 ID 不合法", "api.errors.folderIdInvalid", nil)
		return
	}
	if !h.folderExists(id) {
		fail(c, http.StatusNotFound, "分组不存在", "api.errors.folderNotFound", nil)
		return
	}

	withFeeds, _ := strconv.ParseBool(c.DefaultQuery("with_feeds", "false"))

	var feedIDs []uint
	h.DB.Model(&database.Feed{}).Where("folder_id = ?", id).Pluck("id", &feedIDs)

	err := h.DB.Transaction(func(tx *gorm.DB) error {
		if withFeeds && len(feedIDs) > 0 {
			if err := tx.Where("feed_id IN ?", feedIDs).Delete(&database.Article{}).Error; err != nil {
				return err
			}
			if err := tx.Where("feed_id IN ?", feedIDs).Delete(&database.ArticleTombstone{}).Error; err != nil {
				return err
			}
			if err := tx.Where("feed_id IN ?", feedIDs).Delete(&database.FeedFetchHistory{}).Error; err != nil {
				return err
			}
			if err := tx.Where("feed_id IN ?", feedIDs).Delete(&database.Rule{}).Error; err != nil {
				return err
			}
			if err := tx.Where("id IN ?", feedIDs).Delete(&database.Feed{}).Error; err != nil {
				return err
			}
		} else if len(feedIDs) > 0 {
			if err := tx.Model(&database.Feed{}).Where("folder_id = ?", id).
				Updates(map[string]interface{}{"folder_id": nil, "sort_order": 0}).Error; err != nil {
				return err
			}
		}
		return tx.Delete(&database.Folder{}, id).Error
	})
	if err != nil {
		fail(c, http.StatusInternalServerError, "删除分组失败", "api.errors.deleteFolderFailed", nil)
		return
	}

	message := "分组已删除，其中的订阅已移到未分组"
	key := "api.folder.deletedFeedsMoved"
	if withFeeds {
		message = "分组及其订阅已删除"
		key = "api.folder.deletedWithFeeds"
	}
	c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": message, "data": gin.H{"feeds": len(feedIDs)}}, key, map[string]any{"count": len(feedIDs)}))
}

// ReorderFolders 保存分组排序
func (h *Handler) ReorderFolders(c *gin.Context) {
	var json struct {
		IDs []uint `json:"ids"`
	}
	if err := c.ShouldBindJSON(&json); err != nil || len(json.IDs) == 0 {
		fail(c, http.StatusBadRequest, "请求格式不正确", "api.errors.invalidRequest", nil)
		return
	}

	err := h.DB.Transaction(func(tx *gorm.DB) error {
		for i, id := range json.IDs {
			if err := tx.Model(&database.Folder{}).Where("id = ?", id).
				Update("sort_order", i+1).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		fail(c, http.StatusInternalServerError, "保存顺序失败", "api.errors.saveOrderFailed", nil)
		return
	}

	c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "顺序已保存"}, "api.folder.orderSaved", nil))
}
