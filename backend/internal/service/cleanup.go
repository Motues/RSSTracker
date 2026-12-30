package service

import (
	"rss-tracker-backend/internal/database"
	"rss-tracker-backend/internal/settings"
	"rss-tracker-backend/utils"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// cleanupBatchSize 每批处理的行数，避免一次性把大量文章读进内存
const cleanupBatchSize = 500

// CleanupOldArticles 清理历史文章。
//
// scope = settings.ScopeRead 时只删「已读、未收藏」的超期文章；
// scope = settings.ScopeAll 时超期文章都删（收藏仍然保留）。
// retentionDays <= 0 表示不清理。
//
// 删除前会把 (feed_id, guid) 写入 article_tombstones，
// 这样下次抓取时老文章不会被重新写回、更不会变成未读。
//
// 注意：这里不再自动执行 VACUUM（WAL 模式下会长时间阻塞写入）；
// 需要回收空间时由调用方显式调用 Vacuum 或传 vacuum=true 手动清理。
func CleanupOldArticles(db *gorm.DB, retentionDays int, scope string) (int64, error) {
	if retentionDays <= 0 {
		return 0, nil
	}
	if scope != settings.ScopeAll {
		scope = settings.ScopeRead
	}

	cutoff := time.Now().UTC().AddDate(0, 0, -retentionDays)

	deleted, err := deleteExpiredArticles(db, cutoff, scope, nil)
	if err != nil {
		return deleted, err
	}

	// 墓碑只用于挡住「还会被重新抓回来」的文章：
	// 超过 cutoff 之后，任何被删文章都已早于保留期，抓取阶段也会跳过，可以安全回收
	if res := db.Where("removed_at < ?", cutoff).Delete(&database.ArticleTombstone{}); res.Error != nil {
		utils.Warnf("[Cleanup] 回收过期墓碑失败（可忽略）: %v", res.Error)
	}

	if deleted == 0 {
		return 0, nil
	}

	utils.Infof("[Cleanup] 已清理 %d 篇超过 %d 天的文章（范围 %s，截止 %s）",
		deleted, retentionDays, scope, cutoff.Format("2006-01-02"))

	return deleted, nil
}

// CleanupWithPolicies 按订阅级别的保留策略清理文章：
// 每个订阅优先使用自身的 retention_days 覆盖值，未设置时使用 defaultDays；
// 有效保留天数为 0 表示该订阅永不自动清理。
func CleanupWithPolicies(db *gorm.DB, defaultDays int, scope string) (int64, error) {
	if scope != settings.ScopeAll {
		scope = settings.ScopeRead
	}

	var feeds []database.Feed
	if err := db.Select("id", "retention_days").Find(&feeds).Error; err != nil {
		return 0, err
	}

	now := time.Now().UTC()
	var total int64
	for _, feed := range feeds {
		days := defaultDays
		if feed.RetentionDays != nil {
			days = *feed.RetentionDays
		}
		if days <= 0 {
			continue
		}
		cutoff := now.AddDate(0, 0, -days)
		deleted, err := deleteExpiredArticles(db, cutoff, scope, &feed.ID)
		if err != nil {
			return total, err
		}
		total += deleted
		// 回收该订阅名下已超过其保留期的墓碑
		if res := db.Where("feed_id = ? AND removed_at < ?", feed.ID, cutoff).Delete(&database.ArticleTombstone{}); res.Error != nil {
			utils.Warnf("[Cleanup] 回收 feed#%d 过期墓碑失败（可忽略）: %v", feed.ID, res.Error)
		}
	}
	if total > 0 {
		utils.Infof("[Cleanup] 按订阅策略清理完成，共清理 %d 篇文章（范围 %s）", total, scope)
	}
	return total, nil
}

// VacuumDatabase 回收 SQLite 磁盘空间（手动维护或用户显式请求时执行）。
func VacuumDatabase(db *gorm.DB) error {
	return db.Exec("VACUUM").Error
}

// RecalibrateUnreadCounts 按 articles 实际未读数批量校准各订阅源的 unread_count。
// 用于后台定时校准，替代在 GET /api/feeds/status 里做写操作。
func RecalibrateUnreadCounts(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		return tx.Exec(`UPDATE feeds SET unread_count = (
			SELECT COUNT(*) FROM articles WHERE articles.feed_id = feeds.id AND articles.is_read = 0 AND articles.is_ignored = 0
		)`).Error
	})
}

// deleteExpiredArticles 分批删除超期文章并写入墓碑
func deleteExpiredArticles(db *gorm.DB, cutoff time.Time, scope string, feedID *uint) (int64, error) {
	var total int64
	removedAt := time.Now().UTC()

	for {
		var batch []database.Article
		query := db.Model(&database.Article{}).
			Select("id, feed_id, guid, is_read").
			Where("pub_date < ? AND is_starred = ?", cutoff, false)
		if feedID != nil {
			query = query.Where("feed_id = ?", *feedID)
		}
		if scope != settings.ScopeAll {
			query = query.Where("is_read = ?", true)
		}
		if err := query.Order("id asc").Limit(cleanupBatchSize).Find(&batch).Error; err != nil {
			return total, err
		}
		if len(batch) == 0 {
			break
		}

		tombstones := make([]database.ArticleTombstone, 0, len(batch))
		ids := make([]uint, 0, len(batch))
		unreadPerFeed := make(map[uint]int)
		for _, article := range batch {
			tombstones = append(tombstones, database.ArticleTombstone{
				FeedID:    article.FeedID,
				GUID:      article.GUID,
				RemovedAt: removedAt,
			})
			ids = append(ids, article.ID)
			if !article.IsRead {
				unreadPerFeed[article.FeedID]++
			}
		}

		if err := db.Clauses(clause.OnConflict{DoNothing: true}).
			CreateInBatches(tombstones, 200).Error; err != nil {
			return total, err
		}

		res := db.Where("id IN ?", ids).Delete(&database.Article{})
		if res.Error != nil {
			return total, res.Error
		}
		total += res.RowsAffected

		// 删掉的是未读文章时，同步修正订阅源的未读数
		for feedID, count := range unreadPerFeed {
			if err := db.Model(&database.Feed{}).Where("id = ?", feedID).
				UpdateColumn("unread_count", gorm.Expr("MAX(unread_count - ?, 0)", count)).Error; err != nil {
				utils.Warnf("[Cleanup] 修正 feed#%d 未读数失败: %v", feedID, err)
			}
		}

		if res.RowsAffected == 0 || len(batch) < cleanupBatchSize {
			break
		}
	}

	return total, nil
}
