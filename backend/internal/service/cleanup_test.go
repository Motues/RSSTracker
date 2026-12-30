package service

import (
	"rss-tracker-backend/internal/database"
	"rss-tracker-backend/internal/settings"
	"testing"
	"time"

	"gorm.io/gorm"
)

func TestCleanupOldArticlesUTCBoundaryAndTombstones(t *testing.T) {
	db := newServiceTestDB(t)
	feed := database.Feed{URL: "https://example.com/feed", HasSynced: true, UnreadCount: 3}
	if err := db.Create(&feed).Error; err != nil {
		t.Fatalf("create feed: %v", err)
	}
	now := time.Now().UTC()
	old := now.AddDate(0, 0, -31)
	recent := now.AddDate(0, 0, -29)
	articles := []database.Article{
		{FeedID: feed.ID, GUID: "old-read", PubDate: old, IsRead: true},
		{FeedID: feed.ID, GUID: "old-unread", PubDate: old, IsRead: false},
		{FeedID: feed.ID, GUID: "old-starred", PubDate: old, IsRead: true, IsStarred: true},
		{FeedID: feed.ID, GUID: "recent-read", PubDate: recent, IsRead: true},
	}
	for i := range articles {
		if err := db.Create(&articles[i]).Error; err != nil {
			t.Fatalf("create article: %v", err)
		}
	}

	// 默认范围 read：只删已读、未收藏的超期文章
	deleted, err := CleanupOldArticles(db, 30, settings.ScopeRead)
	if err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("deleted = %d, want 1", deleted)
	}
	var tombstone database.ArticleTombstone
	if err := db.Where("feed_id = ? AND guid = ?", feed.ID, "old-read").First(&tombstone).Error; err != nil {
		t.Fatalf("tombstone for old-read not written: %v", err)
	}
	if tombstone.RemovedAt.Location() != time.UTC {
		t.Fatalf("tombstone removed_at not UTC: %s", tombstone.RemovedAt.Location())
	}
	assertArticleExists(t, db, "old-unread", true)
	assertArticleExists(t, db, "old-starred", true)
	assertArticleExists(t, db, "recent-read", true)
	assertArticleExists(t, db, "old-read", false)

	// 范围 all：超期未读也会被删（收藏仍保留），并修正未读数
	deleted, err = CleanupOldArticles(db, 30, settings.ScopeAll)
	if err != nil {
		t.Fatalf("cleanup all: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("deleted(all) = %d, want 1", deleted)
	}
	assertArticleExists(t, db, "old-unread", false)
	assertArticleExists(t, db, "old-starred", true)

	// 校准未读数：当前仅剩 recent-read(已读) 与 old-starred(已读)，未读应为 0
	if err := RecalibrateUnreadCounts(db); err != nil {
		t.Fatalf("recalibrate: %v", err)
	}
	var stored database.Feed
	db.First(&stored, feed.ID)
	if stored.UnreadCount != 0 {
		t.Fatalf("unread_count after recalibrate = %d, want 0", stored.UnreadCount)
	}
}

func assertArticleExists(t *testing.T, db *gorm.DB, guid string, want bool) {
	t.Helper()
	var count int64
	db.Model(&database.Article{}).Where("guid = ?", guid).Count(&count)
	if (count > 0) != want {
		t.Fatalf("article %s exists=%v, want %v", guid, count > 0, want)
	}
}
