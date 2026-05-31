package database

import (
	"time"
)

type Feed struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	URL         string    `gorm:"unique;not null" json:"url"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	LastFetch   time.Time `json:"last_fetch"`
	UnreadCount int       `gorm:"default:0" json:"unread_count"`
	FailCount    int       `gorm:"default:0" json:"fail_count"`
	IsFailed     bool      `gorm:"default:false" json:"is_failed"`
	SuggestedURL string    `json:"suggested_url"`
}

type Article struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	FeedID      uint      `json:"feed_id"`
	GUID        string    `gorm:"uniqueIndex" json:"guid"`
	Title       string    `json:"title"`
	Link        string    `json:"link"`
	PubDate     time.Time `json:"pub_date"`
	Description string    `json:"description"`
	IsRead      bool      `gorm:"default:false" json:"is_read"`
}
