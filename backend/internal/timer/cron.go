package timer

import (
	"context"
	"fmt"
	"log"
	"rss-tracker-backend/config"
	"rss-tracker-backend/internal/database"
	"rss-tracker-backend/internal/service"
	"strings"
	"time"

	"github.com/robfig/cron/v3"
	"gorm.io/gorm"
)

// InitTimer 注册定时任务：定期抓取 + 定期清理历史文章
func InitTimer(db *gorm.DB, cfg *config.Config) {
	c := cron.New()

	// 1. 定期抓取（间隔由 FETCH_INTERVAL 配置，默认 8h）
	fetchSpec := scheduleSpec(cfg.FetchInterval, "8h")
	_, err := c.AddFunc(fetchSpec, func() {
		log.Println("[Cron] 开始定时抓取订阅源...")
		var feeds []database.Feed
		if err := db.Find(&feeds).Error; err != nil {
			log.Printf("[Cron] 读取订阅源失败: %v", err)
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()

		summary := service.FetchAll(ctx, db, feeds, cfg.FetchConcurrency)
		log.Printf("[Cron] 抓取完成：成功 %d / 失败 %d，新增 %d 篇文章", summary.Succeeded, summary.Failed, summary.NewArticles)
	})
	if err != nil {
		log.Fatalf("Failed to start cron: %v", err)
	}

	// 2. 定期清理历史文章（默认 30 天前且已读的）
	if cfg.ArticleRetentionDays > 0 {
		cleanupSpec := fmt.Sprintf("@every %dm", cfg.CleanupIntervalMinutes)
		if cfg.CleanupIntervalMinutes <= 0 {
			cleanupSpec = "@every 12h"
		}
		_, err := c.AddFunc(cleanupSpec, func() {
			if _, err := service.CleanupOldArticles(db, cfg.ArticleRetentionDays); err != nil {
				log.Printf("[Cron] 清理历史文章失败: %v", err)
			}
		})
		if err != nil {
			log.Printf("Warning: 清理任务注册失败: %v", err)
		}

		// 启动时先清理一次，避免长期未重启导致数据堆积
		go func() {
			time.Sleep(30 * time.Second)
			if _, err := service.CleanupOldArticles(db, cfg.ArticleRetentionDays); err != nil {
				log.Printf("[Cleanup] 启动清理失败: %v", err)
			}
		}()
	}

	c.Start()
	log.Printf("[Cron] 定时任务已启动（抓取间隔 %s，保留 %d 天）", fetchSpec, cfg.ArticleRetentionDays)
}

// scheduleSpec 把配置值转换成 cron 表达式，支持 "8h" 与 "@every 8h" 两种写法
func scheduleSpec(value, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		value = fallback
	}
	if strings.HasPrefix(value, "@") || strings.Count(value, " ") >= 4 {
		return value
	}
	return "@every " + value
}
