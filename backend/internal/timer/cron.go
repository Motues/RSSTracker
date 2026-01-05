package timer

import (
	"log"
	"rss-tracker-backend/internal/database"
	"rss-tracker-backend/internal/service"

	"github.com/robfig/cron/v3"
	"gorm.io/gorm"
)

func InitTimer(db *gorm.DB) {
	// 使用 cron/v3 库
	c := cron.New()

	// 每 30 分钟执行一次抓取任务
	_, err := c.AddFunc("@every 30m", func() {
		log.Println("Starting scheduled RSS fetch...")
		var feeds []database.Feed
		if err := db.Find(&feeds).Error; err != nil {
			log.Printf("Error fetching feeds from DB: %v", err)
			return
		}

		for _, feed := range feeds {
			// 开启并发抓取
			go func(f database.Feed) {
				if err := service.FetchAndSync(db, &f); err != nil {
					log.Printf("Error syncing feed %s: %v", f.URL, err)
				}
			}(feed)
		}
	})

	if err != nil {
		log.Fatalf("Failed to start cron: %v", err)
	}

	c.Start()
}
