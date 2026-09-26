package service

import (
	"log"
	"rss-tracker-backend/internal/database"
	"time"

	"gorm.io/gorm"
)

// CleanupOldArticles 清理历史文章：只删除「已读、未收藏且发布时间超过 retentionDays 天」的文章。
// 未读与已收藏文章永远不会被自动删除。retentionDays <= 0 表示不清理。
func CleanupOldArticles(db *gorm.DB, retentionDays int) (int64, error) {
	if retentionDays <= 0 {
		return 0, nil
	}

	cutoff := time.Now().AddDate(0, 0, -retentionDays)

	res := db.Where("is_read = ? AND is_starred = ? AND pub_date < ?", true, false, cutoff).
		Delete(&database.Article{})
	if res.Error != nil {
		return 0, res.Error
	}

	if res.RowsAffected == 0 {
		return 0, nil
	}

	log.Printf("[Cleanup] 已清理 %d 篇超过 %d 天的已读文章（截止 %s）", res.RowsAffected, retentionDays, cutoff.Format("2006-01-02"))

	// 回收磁盘空间（尽力而为，失败不影响主流程）
	if err := db.Exec("VACUUM").Error; err != nil {
		log.Printf("[Cleanup] VACUUM 失败（可忽略）: %v", err)
	}

	return res.RowsAffected, nil
}
