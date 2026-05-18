package timer

import (
	"log"
	"rss-tracker-backend/internal/database"
	"rss-tracker-backend/internal/service"
	"time"

	"github.com/robfig/cron/v3"
	"gorm.io/gorm"
)

func InitTimer(db *gorm.DB) {
	c := cron.New()

	// 每 8 小时执行一次抓取任务
	_, err := c.AddFunc("@every 8h", func() {
		log.Println("Starting scheduled RSS fetch...")
		var feeds []database.Feed
		if err := db.Find(&feeds).Error; err != nil {
			log.Printf("Error fetching feeds from DB: %v", err)
			return
		}

		// 串行抓取，每个订阅间隔 3 秒，避免同时对服务器产生带宽峰值
		for i, feed := range feeds {
			if i > 0 {
				time.Sleep(3 * time.Second)
			}

			func(f database.Feed) {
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
