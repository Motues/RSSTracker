package database

import (
	"time"
)

// Folder 订阅分组（文件夹），Feed.FolderID 为空表示未分组
type Folder struct {
	ID        uint   `gorm:"primaryKey" json:"id"`
	Name      string `gorm:"not null" json:"name"`
	SortOrder int    `gorm:"default:0;index" json:"sort_order"`
}

type Feed struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	URL         string    `gorm:"unique;not null" json:"url"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	LastFetch   time.Time `json:"last_fetch"`

	// CustomTitle 用户自定义标题，非空时优先展示，不会被抓取覆盖
	CustomTitle string `json:"custom_title"`
	// FolderID 所属分组，nil 表示未分组
	FolderID *uint `gorm:"index" json:"folder_id"`
	// SortOrder 分组内排序，越小越靠前
	SortOrder int `gorm:"default:0" json:"sort_order"`

	UnreadCount int  `gorm:"default:0" json:"unread_count"`
	FailCount   int  `gorm:"default:0" json:"fail_count"`
	IsFailed    bool `gorm:"default:false" json:"is_failed"`

	// LastError 最近一次抓取失败的原因（成功时清空）
	LastError string `json:"last_error"`
	// LastDurationMs 最近一次抓取耗时（毫秒）
	LastDurationMs int64 `json:"last_duration_ms"`

	SuggestedURL string `json:"suggested_url"`

	// DisplayTitle 非持久化字段，返回给前端时填充（自定义标题优先）
	DisplayTitle string `gorm:"-" json:"display_title"`
}

// ResolveDisplayTitle 根据自定义标题填充展示用标题
func (f *Feed) ResolveDisplayTitle() string {
	if f.CustomTitle != "" {
		return f.CustomTitle
	}
	if f.Title != "" {
		return f.Title
	}
	return f.URL
}

type Article struct {
	ID     uint `gorm:"primaryKey" json:"id"`
	FeedID uint `gorm:"uniqueIndex:idx_feed_guid,priority:1;index" json:"feed_id"`
	// GUID 与 FeedID 组成复合唯一索引，避免不同订阅源相同 GUID 互相挤掉
	GUID        string    `gorm:"uniqueIndex:idx_feed_guid,priority:2" json:"guid"`
	Title       string    `json:"title"`
	Link        string    `json:"link"`
	PubDate     time.Time `gorm:"index" json:"pub_date"`
	Description string    `json:"description"`
	IsRead      bool      `gorm:"default:false;index" json:"is_read"`
	IsStarred   bool      `gorm:"default:false;index" json:"is_starred"`
}
