package handler

import (
	"encoding/json"
	"net/http"
	"rss-tracker-backend/internal/database"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type savedFilterParams struct {
	Keyword      string `json:"keyword"`
	FilterStatus string `json:"filter_status"`
	StarredOnly  bool   `json:"starred_only"`
	TimeRange    string `json:"time_range"`
	SortOrder    string `json:"sort_order"`
	ViewMode     string `json:"view_mode"`
	Grouped      bool   `json:"grouped"`
	PageSize     int    `json:"page_size"`
	FeedID       *uint  `json:"feed_id"`
	FolderID     *uint  `json:"folder_id"`
}

type savedFilterDTO struct {
	ID        uint              `json:"id"`
	Name      string            `json:"name"`
	Params    savedFilterParams `json:"params"`
	SortOrder int               `json:"sort_order"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
}

type savedFilterPayload struct {
	Name      *string            `json:"name"`
	Params    *savedFilterParams `json:"params"`
	SortOrder *int               `json:"sort_order"`
}

func normalizeSavedFilterParams(p savedFilterParams) (savedFilterParams, string, string) {
	p.Keyword = strings.TrimSpace(p.Keyword)
	if len([]rune(p.Keyword)) > 200 {
		return p, "关键词不能超过 200 个字符", "api.errors.keywordTooLong"
	}
	switch p.FilterStatus {
	case "unread", "all", "read":
	default:
		return p, "阅读状态筛选不合法", "api.errors.invalidSavedFilter"
	}
	switch p.TimeRange {
	case "all", "today", "3d", "7d", "30d":
	default:
		return p, "时间范围筛选不合法", "api.errors.invalidSavedFilter"
	}
	switch p.SortOrder {
	case "desc", "asc":
	default:
		return p, "排序方式筛选不合法", "api.errors.invalidSavedFilter"
	}
	switch p.ViewMode {
	case "card", "compact", "title":
	default:
		return p, "视图模式不合法", "api.errors.invalidSavedFilter"
	}
	switch p.PageSize {
	case 10, 20, 50, 100:
	default:
		return p, "每页数量不合法", "api.errors.invalidSavedFilter"
	}
	if p.FeedID != nil && *p.FeedID == 0 {
		p.FeedID = nil
	}
	if p.FolderID != nil && *p.FolderID == 0 {
		p.FolderID = nil
	}
	return p, "", ""
}

func (h *Handler) validateSavedFilterParams(c *gin.Context, p savedFilterParams) (savedFilterParams, bool) {
	normalized, msg, key := normalizeSavedFilterParams(p)
	if key != "" {
		fail(c, http.StatusBadRequest, msg, key, nil)
		return normalized, false
	}
	if normalized.FeedID != nil && !h.feedExists(*normalized.FeedID) {
		fail(c, http.StatusBadRequest, "订阅不存在", "api.errors.feedNotFound", nil)
		return normalized, false
	}
	if normalized.FolderID != nil && !h.folderExists(*normalized.FolderID) {
		fail(c, http.StatusBadRequest, "分组不存在", "api.errors.folderNotFound", nil)
		return normalized, false
	}
	return normalized, true
}

func savedFilterFromModel(item database.SavedFilter) savedFilterDTO {
	params := savedFilterParams{
		FilterStatus: "unread",
		TimeRange:    "all",
		SortOrder:    "desc",
		ViewMode:     "card",
		PageSize:     10,
	}
	if strings.TrimSpace(item.Params) != "" {
		_ = json.Unmarshal([]byte(item.Params), &params)
	}
	return savedFilterDTO{
		ID:        item.ID,
		Name:      item.Name,
		Params:    params,
		SortOrder: item.SortOrder,
		CreatedAt: item.CreatedAt,
		UpdatedAt: item.UpdatedAt,
	}
}

func (h *Handler) GetSavedFilters(c *gin.Context) {
	var items []database.SavedFilter
	if err := h.DB.Order("sort_order asc").Order("id asc").Find(&items).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取已保存筛选失败", "api.errors.readSavedFiltersFailed", nil)
		return
	}
	result := make([]savedFilterDTO, 0, len(items))
	for _, item := range items {
		result = append(result, savedFilterFromModel(item))
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": result})
}

func (h *Handler) CreateSavedFilter(c *gin.Context) {
	var payload savedFilterPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		fail(c, http.StatusBadRequest, "请求格式不正确", "api.errors.invalidRequest", nil)
		return
	}
	if payload.Name == nil || payload.Params == nil {
		fail(c, http.StatusBadRequest, "请填写筛选名称与条件", "api.errors.savedFilterInvalid", nil)
		return
	}
	name := strings.TrimSpace(*payload.Name)
	if name == "" || len([]rune(name)) > 60 {
		fail(c, http.StatusBadRequest, "筛选名称不能为空且不超过 60 个字符", "api.errors.savedFilterNameInvalid", nil)
		return
	}
	var count int64
	h.DB.Model(&database.SavedFilter{}).Where("name = ?", name).Count(&count)
	if count > 0 {
		fail(c, http.StatusBadRequest, "同名筛选已存在", "api.errors.savedFilterNameExists", nil)
		return
	}
	params, ok := h.validateSavedFilterParams(c, *payload.Params)
	if !ok {
		return
	}
	raw, err := json.Marshal(params)
	if err != nil {
		fail(c, http.StatusInternalServerError, "保存筛选失败", "api.errors.saveSavedFilterFailed", nil)
		return
	}
	var maxOrder int
	h.DB.Model(&database.SavedFilter{}).Select("COALESCE(MAX(sort_order), 0)").Scan(&maxOrder)
	item := database.SavedFilter{Name: name, Params: string(raw), SortOrder: maxOrder + 1}
	if payload.SortOrder != nil {
		item.SortOrder = *payload.SortOrder
	}
	if err := h.DB.Create(&item).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存筛选失败", "api.errors.saveSavedFilterFailed", nil)
		return
	}
	c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "筛选已保存", "data": savedFilterFromModel(item)}, "api.savedFilter.created", nil))
}

func (h *Handler) UpdateSavedFilter(c *gin.Context) {
	id, ok := pathUint(c, "id")
	if !ok {
		fail(c, http.StatusBadRequest, "筛选 ID 不合法", "api.errors.savedFilterIdInvalid", nil)
		return
	}
	var item database.SavedFilter
	if err := h.DB.First(&item, id).Error; err != nil {
		fail(c, http.StatusNotFound, "筛选不存在", "api.errors.savedFilterNotFound", nil)
		return
	}
	var payload savedFilterPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		fail(c, http.StatusBadRequest, "请求格式不正确", "api.errors.invalidRequest", nil)
		return
	}
	if payload.Name != nil {
		name := strings.TrimSpace(*payload.Name)
		if name == "" || len([]rune(name)) > 60 {
			fail(c, http.StatusBadRequest, "筛选名称不能为空且不超过 60 个字符", "api.errors.savedFilterNameInvalid", nil)
			return
		}
		var count int64
		h.DB.Model(&database.SavedFilter{}).Where("name = ? AND id != ?", name, id).Count(&count)
		if count > 0 {
			fail(c, http.StatusBadRequest, "同名筛选已存在", "api.errors.savedFilterNameExists", nil)
			return
		}
		item.Name = name
	}
	if payload.Params != nil {
		params, valid := h.validateSavedFilterParams(c, *payload.Params)
		if !valid {
			return
		}
		raw, err := json.Marshal(params)
		if err != nil {
			fail(c, http.StatusInternalServerError, "保存筛选失败", "api.errors.saveSavedFilterFailed", nil)
			return
		}
		item.Params = string(raw)
	}
	if payload.SortOrder != nil {
		item.SortOrder = *payload.SortOrder
	}
	if err := h.DB.Save(&item).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存筛选失败", "api.errors.saveSavedFilterFailed", nil)
		return
	}
	c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "筛选已保存", "data": savedFilterFromModel(item)}, "api.savedFilter.updated", nil))
}

func (h *Handler) DeleteSavedFilter(c *gin.Context) {
	id, ok := pathUint(c, "id")
	if !ok {
		fail(c, http.StatusBadRequest, "筛选 ID 不合法", "api.errors.savedFilterIdInvalid", nil)
		return
	}
	res := h.DB.Delete(&database.SavedFilter{}, id)
	if res.Error != nil {
		fail(c, http.StatusInternalServerError, "删除筛选失败", "api.errors.deleteSavedFilterFailed", nil)
		return
	}
	if res.RowsAffected == 0 {
		fail(c, http.StatusNotFound, "筛选不存在", "api.errors.savedFilterNotFound", nil)
		return
	}
	c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "筛选已删除"}, "api.savedFilter.deleted", nil))
}
