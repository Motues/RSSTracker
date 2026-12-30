package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"rss-tracker-backend/internal/database"
	"rss-tracker-backend/internal/settings"
	"rss-tracker-backend/utils"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// BackupVersion 当前 JSON 备份格式版本
const BackupVersion = 1

// BackupSavedFilter 备份中的保存筛选
type BackupSavedFilter struct {
	ID        uint            `json:"id"`
	Name      string          `json:"name"`
	Params    json.RawMessage `json:"params"`
	SortOrder int             `json:"sort_order"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
}

// BackupPayload 完整 JSON 备份内容（不含账号密码与 API 令牌等敏感凭据）
type BackupPayload struct {
	Version      int                         `json:"version"`
	ExportedAt   time.Time                   `json:"exported_at"`
	AppVersion   string                      `json:"app_version,omitempty"`
	Settings     settings.Settings           `json:"settings"`
	Folders      []database.Folder           `json:"folders"`
	Feeds        []database.Feed             `json:"feeds"`
	Articles     []database.Article          `json:"articles"`
	Tombstones   []database.ArticleTombstone `json:"tombstones"`
	Rules        []database.Rule             `json:"rules"`
	SavedFilters []BackupSavedFilter         `json:"saved_filters"`
}

// BackupCounts 恢复/导出统计
type BackupCounts struct {
	Folders      int `json:"folders"`
	Feeds        int `json:"feeds"`
	Articles     int `json:"articles"`
	Tombstones   int `json:"tombstones"`
	Rules        int `json:"rules"`
	SavedFilters int `json:"saved_filters"`
}

// ExportBackup 读取数据库全部业务数据生成备份结构。
func ExportBackup(db *gorm.DB, current settings.Settings) (*BackupPayload, error) {
	payload := &BackupPayload{
		Version:    BackupVersion,
		ExportedAt: time.Now().UTC(),
		Settings:   current,
	}
	if err := db.Order("id asc").Find(&payload.Folders).Error; err != nil {
		return nil, err
	}
	if err := db.Order("id asc").Find(&payload.Feeds).Error; err != nil {
		return nil, err
	}
	for i := range payload.Feeds {
		payload.Feeds[i].DisplayTitle = ""
	}
	if err := db.Order("id asc").Find(&payload.Articles).Error; err != nil {
		return nil, err
	}
	if err := db.Order("id asc").Find(&payload.Tombstones).Error; err != nil {
		return nil, err
	}
	if err := db.Order("id asc").Find(&payload.Rules).Error; err != nil {
		return nil, err
	}
	var filters []database.SavedFilter
	if err := db.Order("id asc").Find(&filters).Error; err != nil {
		return nil, err
	}
	payload.SavedFilters = make([]BackupSavedFilter, 0, len(filters))
	for _, f := range filters {
		params := json.RawMessage(strings.TrimSpace(f.Params))
		if len(params) == 0 {
			params = json.RawMessage("{}")
		}
		payload.SavedFilters = append(payload.SavedFilters, BackupSavedFilter{
			ID: f.ID, Name: f.Name, Params: params, SortOrder: f.SortOrder,
			CreatedAt: f.CreatedAt, UpdatedAt: f.UpdatedAt,
		})
	}
	return payload, nil
}

func validateStoredURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("订阅链接不能为空")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" {
		return "", fmt.Errorf("订阅链接格式不正确: %s", raw)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", fmt.Errorf("订阅链接仅支持 http/https: %s", raw)
	}
	return trimmed, nil
}

// ValidateBackup 校验备份结构、引用完整性与设置取值，不修改数据库。
func ValidateBackup(payload *BackupPayload) error {
	if payload == nil {
		return errors.New("备份内容为空")
	}
	if payload.Version != BackupVersion {
		return fmt.Errorf("不支持的备份版本: %d", payload.Version)
	}
	if err := settings.Validate(payload.Settings); err != nil {
		return fmt.Errorf("备份中的设置不合法: %w", err)
	}
	if _, err := settings.NormalizeInterval(payload.Settings.FetchInterval); err != nil {
		return fmt.Errorf("备份中的抓取间隔不合法: %w", err)
	}
	if len(payload.Articles) > 2000000 {
		return errors.New("备份文章数量过大")
	}

	folderIDs := make(map[uint]bool, len(payload.Folders))
	for i := range payload.Folders {
		f := &payload.Folders[i]
		if f.ID == 0 {
			return errors.New("分组 ID 不能为 0")
		}
		if folderIDs[f.ID] {
			return fmt.Errorf("分组 ID 重复: %d", f.ID)
		}
		folderIDs[f.ID] = true
		f.Name = strings.TrimSpace(f.Name)
		if f.Name == "" {
			return fmt.Errorf("分组 %d 名称为空", f.ID)
		}
	}
	feedIDs := make(map[uint]bool, len(payload.Feeds))
	feedURLs := make(map[string]bool, len(payload.Feeds))
	for i := range payload.Feeds {
		f := &payload.Feeds[i]
		if f.ID == 0 {
			return errors.New("订阅 ID 不能为 0")
		}
		if feedIDs[f.ID] {
			return fmt.Errorf("订阅 ID 重复: %d", f.ID)
		}
		feedIDs[f.ID] = true
		normalized, err := validateStoredURL(f.URL)
		if err != nil {
			return err
		}
		if feedURLs[normalized] {
			return fmt.Errorf("订阅链接重复: %s", normalized)
		}
		feedURLs[normalized] = true
		f.URL = normalized
		f.DisplayTitle = ""
		if f.FolderID != nil && !folderIDs[*f.FolderID] {
			return fmt.Errorf("订阅 %d 引用了不存在的分组 %d", f.ID, *f.FolderID)
		}
		if f.RetentionDays != nil && (*f.RetentionDays < 0 || *f.RetentionDays > settings.MaxRetentionDays) {
			return fmt.Errorf("订阅 %d 的保留天数不合法", f.ID)
		}
		if f.FetchPriority < -1 || f.FetchPriority > 1 {
			return fmt.Errorf("订阅 %d 的抓取优先级不合法", f.ID)
		}
		if f.FetchInterval != "" {
			if _, err := settings.NormalizeInterval(f.FetchInterval); err != nil {
				return fmt.Errorf("订阅 %d 的抓取间隔不合法", f.ID)
			}
		}
		if f.AutoDisableAfterFailures < 0 || f.AutoDisableAfterFailures > 100 {
			return fmt.Errorf("订阅 %d 的自动暂停失败次数不合法", f.ID)
		}
	}
	articleIDs := make(map[uint]bool, len(payload.Articles))
	seenGUID := make(map[string]bool, len(payload.Articles))
	validArticles := make([]database.Article, 0, len(payload.Articles))
	for i := range payload.Articles {
		a := payload.Articles[i]
		if a.ID == 0 {
			return errors.New("文章 ID 不能为 0")
		}
		if articleIDs[a.ID] {
			return fmt.Errorf("文章 ID 重复: %d", a.ID)
		}
		if !feedIDs[a.FeedID] {
			return fmt.Errorf("文章 %d 引用了不存在的订阅 %d", a.ID, a.FeedID)
		}
		if strings.TrimSpace(a.GUID) == "" {
			return fmt.Errorf("文章 %d 的 GUID 为空", a.ID)
		}
		key := fmt.Sprintf("%d|%s", a.FeedID, a.GUID)
		if seenGUID[key] {
			return fmt.Errorf("文章 GUID 重复: feed=%d guid=%s", a.FeedID, a.GUID)
		}
		seenGUID[key] = true
		articleIDs[a.ID] = true
		a.Link = sanitizeArticleLink(a.Link)
		a.PubDate = a.PubDate.UTC()
		if a.HighlightColor != "" && !IsValidHighlightColor(a.HighlightColor) {
			a.HighlightColor = "amber"
		}
		validArticles = append(validArticles, a)
	}
	payload.Articles = validArticles
	tombIDs := make(map[uint]bool, len(payload.Tombstones))
	tombKeys := make(map[string]bool, len(payload.Tombstones))
	validTombstones := make([]database.ArticleTombstone, 0, len(payload.Tombstones))
	for i := range payload.Tombstones {
		t := payload.Tombstones[i]
		if t.ID == 0 {
			return errors.New("删除记录 ID 不能为 0")
		}
		if tombIDs[t.ID] {
			return fmt.Errorf("删除记录 ID 重复: %d", t.ID)
		}
		if !feedIDs[t.FeedID] {
			return fmt.Errorf("删除记录 %d 引用了不存在的订阅 %d", t.ID, t.FeedID)
		}
		key := fmt.Sprintf("%d|%s", t.FeedID, t.GUID)
		if tombKeys[key] {
			continue
		}
		tombKeys[key] = true
		tombIDs[t.ID] = true
		t.RemovedAt = t.RemovedAt.UTC()
		validTombstones = append(validTombstones, t)
	}
	payload.Tombstones = validTombstones
	ruleIDs := make(map[uint]bool, len(payload.Rules))
	for i := range payload.Rules {
		r := &payload.Rules[i]
		if r.ID == 0 {
			return errors.New("规则 ID 不能为 0")
		}
		if ruleIDs[r.ID] {
			return fmt.Errorf("规则 ID 重复: %d", r.ID)
		}
		ruleIDs[r.ID] = true
		if r.FeedID != nil && !feedIDs[*r.FeedID] {
			return fmt.Errorf("规则 %d 引用了不存在的订阅 %d", r.ID, *r.FeedID)
		}
		if r.HighlightColor != "" && !IsValidHighlightColor(r.HighlightColor) {
			return fmt.Errorf("规则 %d 的高亮颜色不合法", r.ID)
		}
	}
	filterIDs := make(map[uint]bool, len(payload.SavedFilters))
	for i := range payload.SavedFilters {
		f := &payload.SavedFilters[i]
		if f.ID == 0 {
			return errors.New("保存筛选 ID 不能为 0")
		}
		if filterIDs[f.ID] {
			return fmt.Errorf("保存筛选 ID 重复: %d", f.ID)
		}
		filterIDs[f.ID] = true
		f.Name = strings.TrimSpace(f.Name)
		if f.Name == "" {
			return fmt.Errorf("保存筛选 %d 名称为空", f.ID)
		}
		var obj map[string]any
		if len(f.Params) == 0 || json.Unmarshal(f.Params, &obj) != nil {
			return fmt.Errorf("保存筛选 %d 的条件格式不正确", f.ID)
		}
	}
	return nil
}

// RestoreBackup 在事务中清空业务数据并写入备份内容（不影响账号与 API 令牌）。
func RestoreBackup(db *gorm.DB, payload *BackupPayload) (BackupCounts, error) {
	counts := BackupCounts{}
	if err := ValidateBackup(payload); err != nil {
		return counts, err
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		deletes := []string{
			"DELETE FROM articles",
			"DELETE FROM article_tombstones",
			"DELETE FROM feeds",
			"DELETE FROM folders",
			"DELETE FROM rules",
			"DELETE FROM saved_filters",
			"DELETE FROM settings WHERE name IN ('retention_days','retention_scope','fetch_concurrency','fetch_interval')",
		}
		for _, stmt := range deletes {
			if err := tx.Exec(stmt).Error; err != nil {
				return err
			}
		}
		if len(payload.Folders) > 0 {
			if err := tx.Create(&payload.Folders).Error; err != nil {
				return err
			}
		}
		if len(payload.Feeds) > 0 {
			if err := tx.CreateInBatches(&payload.Feeds, 100).Error; err != nil {
				return err
			}
		}
		if len(payload.Articles) > 0 {
			if err := tx.CreateInBatches(&payload.Articles, 200).Error; err != nil {
				return err
			}
		}
		if len(payload.Tombstones) > 0 {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&payload.Tombstones, 200).Error; err != nil {
				return err
			}
		}
		if len(payload.Rules) > 0 {
			if err := tx.Create(&payload.Rules).Error; err != nil {
				return err
			}
		}
		if len(payload.SavedFilters) > 0 {
			filters := make([]database.SavedFilter, 0, len(payload.SavedFilters))
			for _, f := range payload.SavedFilters {
				filters = append(filters, database.SavedFilter{
					ID: f.ID, Name: f.Name, Params: string(f.Params), SortOrder: f.SortOrder,
					CreatedAt: f.CreatedAt, UpdatedAt: f.UpdatedAt,
				})
			}
			if err := tx.Create(&filters).Error; err != nil {
				return err
			}
		}
		settingRows := []database.Setting{
			{Name: "retention_days", Value: fmt.Sprintf("%d", payload.Settings.RetentionDays)},
			{Name: "retention_scope", Value: payload.Settings.RetentionScope},
			{Name: "fetch_concurrency", Value: fmt.Sprintf("%d", payload.Settings.FetchConcurrency)},
			{Name: "fetch_interval", Value: payload.Settings.FetchInterval},
		}
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "name"}},
			DoUpdates: clause.AssignmentColumns([]string{"value"}),
		}).Create(&settingRows).Error; err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE feeds SET unread_count = (
			SELECT COUNT(*) FROM articles WHERE articles.feed_id = feeds.id AND articles.is_read = 0 AND articles.is_ignored = 0
		)`).Error; err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return counts, err
	}
	counts = BackupCounts{
		Folders:      len(payload.Folders),
		Feeds:        len(payload.Feeds),
		Articles:     len(payload.Articles),
		Tombstones:   len(payload.Tombstones),
		Rules:        len(payload.Rules),
		SavedFilters: len(payload.SavedFilters),
	}
	utils.Infof("[Backup] 已恢复备份：分组 %d、订阅 %d、文章 %d、删除记录 %d、规则 %d、筛选 %d",
		counts.Folders, counts.Feeds, counts.Articles, counts.Tombstones, counts.Rules, counts.SavedFilters)
	return counts, nil
}
