package service

import (
	"crypto/md5"
	"fmt"
	"rss-tracker-backend/internal/database"

	"github.com/mmcdole/gofeed"
	"gorm.io/gorm"
)

func FetchAndSync(db *gorm.DB, feed *database.Feed) error {
	fp := gofeed.NewParser()
	parsedFeed, err := fp.ParseURL(feed.URL)
	if err != nil {
		return err
	}

	// 更新 Feed 信息
	db.Model(feed).Updates(database.Feed{
		Title:       parsedFeed.Title,
		Description: parsedFeed.Description,
	})

	// 判断是否是首次同步（可以通过检查是否有已存在的文章来判断）
	var existingArticleCount int64
	db.Model(&database.Article{}).Where("feed_id = ?", feed.ID).Count(&existingArticleCount)
	isFirstSync := existingArticleCount == 0

	for _, item := range parsedFeed.Items {
		guid := item.GUID
		if guid == "" {
			// 使用标题和链接的组合来生成更可靠的唯一标识符
			identifier := item.Title + item.Link
			if item.Published != "" {
				identifier += item.Published
			}
			guid = fmt.Sprintf("%x", md5.Sum([]byte(identifier)))
		}

		var article database.Article
		err := db.Where("guid = ?", guid).First(&article).Error
		if err == gorm.ErrRecordNotFound {
			pubDate := item.PublishedParsed
			if pubDate == nil {
				// 如果没有解析到发布日期，则设为当前时间
				now := db.NowFunc()
				pubDate = &now
			}

			// 根据是否是首次同步来决定是否标记为已读
			isRead := isFirstSync

			newArticle := database.Article{
				FeedID:      feed.ID,
				GUID:        guid,
				Title:       item.Title,
				Link:        item.Link,
				Description: item.Description,
				PubDate:     *pubDate,
				IsRead:      isRead, // 设置阅读状态
			}
			db.Create(&newArticle)

			// 只有非首次同步时才增加未读计数
			if !isFirstSync {
				db.Model(feed).Update("unread_count", gorm.Expr("unread_count + ?", 1))
			}
		}
	}
	return nil
}
