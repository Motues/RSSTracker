// Package settings 管理可运行时修改的设置（保留天数、保留范围、并发数、抓取间隔）。
// 数据库里没有存过的项回退到环境变量默认值，改完立即生效、重启后仍然保留。
package settings

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"rss-tracker-backend/config"
	"rss-tracker-backend/internal/apperr"
	"rss-tracker-backend/internal/database"

	"github.com/robfig/cron/v3"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 保留范围
const (
	// ScopeRead 只删「已读且未收藏」的超期文章（未读永远保留）
	ScopeRead = "read"
	// ScopeAll 超过保留期的文章都删（收藏仍然保留）
	ScopeAll = "all"
)

// 各项取值范围
const (
	MinConcurrency     = 1
	MaxConcurrency     = 32
	MaxRetentionDays   = 3650
	MinIntervalMinutes = 1
)

// settingKeys 落库的键名
const (
	keyRetentionDays  = "retention_days"
	keyRetentionScope = "retention_scope"
	keyConcurrency    = "fetch_concurrency"
	keyFetchInterval  = "fetch_interval"
)

// Settings 一份完整的运行时设置
type Settings struct {
	RetentionDays    int    `json:"retention_days"`
	RetentionScope   string `json:"retention_scope"`
	FetchConcurrency int    `json:"fetch_concurrency"`
	FetchInterval    string `json:"fetch_interval"`
}

// Store 设置的内存缓存 + 落库读写
type Store struct {
	db       *gorm.DB
	defaults Settings

	mu      sync.RWMutex
	current Settings
}

// NewStore 从配置读取默认值，并叠加数据库中已保存的设置
func NewStore(db *gorm.DB, cfg *config.Config) *Store {
	store := &Store{db: db}
	if cfg != nil {
		store.defaults = Settings{
			RetentionDays:    clamp(cfg.ArticleRetentionDays, 0, MaxRetentionDays),
			RetentionScope:   ScopeRead,
			FetchConcurrency: clamp(cfg.FetchConcurrency, MinConcurrency, MaxConcurrency),
			FetchInterval:    cfg.FetchInterval,
		}
	}
	if spec, err := NormalizeInterval(store.defaults.FetchInterval); err == nil {
		store.defaults.FetchInterval = spec
	} else {
		store.defaults.FetchInterval = "@every 8h"
	}

	store.current = store.load()
	return store
}

// Defaults 环境变量给出的默认设置（前端「恢复默认」用）
func (s *Store) Defaults() Settings {
	return s.defaults
}

// Get 读取当前生效的设置（并发安全）
func (s *Store) Get() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.current
}

// load 读取数据库中已保存的设置，覆盖默认值
func (s *Store) load() Settings {
	result := s.defaults
	if s.db == nil {
		return result
	}

	var rows []database.Setting
	if err := s.db.Find(&rows).Error; err != nil {
		return result
	}

	for _, row := range rows {
		switch row.Name {
		case keyRetentionDays:
			if value, err := strconv.Atoi(row.Value); err == nil {
				result.RetentionDays = clamp(value, 0, MaxRetentionDays)
			}
		case keyRetentionScope:
			result.RetentionScope = normalizeScope(row.Value)
		case keyConcurrency:
			if value, err := strconv.Atoi(row.Value); err == nil {
				result.FetchConcurrency = clamp(value, MinConcurrency, MaxConcurrency)
			}
		case keyFetchInterval:
			if spec, err := NormalizeInterval(row.Value); err == nil {
				result.FetchInterval = spec
			}
		}
	}
	return result
}

// Update 校验并保存设置，返回保存后的结果
func (s *Store) Update(next Settings) (Settings, error) {
	// 先严格校验再归一化：超出范围的值直接报错，而不是被悄悄夹到边界
	if err := Validate(next); err != nil {
		return Settings{}, err
	}
	next = normalizeForSave(next)
	if s.db == nil {
		return Settings{}, errors.New("数据库不可用")
	}

	rows := []database.Setting{
		{Name: keyRetentionDays, Value: strconv.Itoa(next.RetentionDays)},
		{Name: keyRetentionScope, Value: next.RetentionScope},
		{Name: keyConcurrency, Value: strconv.Itoa(next.FetchConcurrency)},
		{Name: keyFetchInterval, Value: next.FetchInterval},
	}
	if err := s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "name"}},
		DoUpdates: clause.AssignmentColumns([]string{"value"}),
	}).Create(&rows).Error; err != nil {
		return Settings{}, err
	}

	s.mu.Lock()
	s.current = next
	s.mu.Unlock()

	return next, nil
}

// Validate 校验设置取值（严格：越界直接报错，不做静默夹取）
func Validate(next Settings) error {
	if next.RetentionDays < 0 || next.RetentionDays > MaxRetentionDays {
		return apperr.New("api.errors.retentionDaysOutOfRange", fmt.Sprintf("保留天数需要在 0（不自动清理）到 %d 之间", MaxRetentionDays), map[string]any{"max": MaxRetentionDays})
	}
	if next.RetentionScope != ScopeRead && next.RetentionScope != ScopeAll {
		return apperr.New("api.errors.invalidRetentionScope", fmt.Sprintf("保留范围只能是 %s 或 %s", ScopeRead, ScopeAll), map[string]any{"read": ScopeRead, "all": ScopeAll})
	}
	if next.FetchConcurrency < MinConcurrency || next.FetchConcurrency > MaxConcurrency {
		return apperr.New("api.errors.concurrencyOutOfRange", fmt.Sprintf("并发数需要在 %d 到 %d 之间", MinConcurrency, MaxConcurrency), map[string]any{"min": MinConcurrency, "max": MaxConcurrency})
	}
	if _, err := NormalizeInterval(next.FetchInterval); err != nil {
		return err
	}
	return nil
}

// Normalize 归一化取值（范围修正 + 间隔写法统一）。
// 用于读取环境变量默认值与数据库历史值，保证内部值一定合法。
func Normalize(next Settings) Settings {
	next.RetentionDays = clamp(next.RetentionDays, 0, MaxRetentionDays)
	next.RetentionScope = normalizeScope(next.RetentionScope)
	next.FetchConcurrency = clamp(next.FetchConcurrency, MinConcurrency, MaxConcurrency)
	if spec, err := NormalizeInterval(next.FetchInterval); err == nil {
		next.FetchInterval = spec
	}
	return next
}

// normalizeForSave 保存前的归一化：只统一写法，不做范围夹取（范围由 Validate 把关）
func normalizeForSave(next Settings) Settings {
	next.RetentionScope = normalizeScope(next.RetentionScope)
	if spec, err := NormalizeInterval(next.FetchInterval); err == nil {
		next.FetchInterval = spec
	}
	return next
}

// NormalizeInterval 把 "8h" / "@every 8h" / "0 */6 * * *" 统一成 cron 可用的表达式
func NormalizeInterval(value string) (string, error) {
	spec := strings.TrimSpace(value)
	if spec == "" {
		return "", apperr.New("api.errors.intervalRequired", "抓取间隔不能为空", nil)
	}
	// "8h" 这种简写补成 "@every 8h"；标准的 5 段 cron 表达式原样保留
	if !strings.HasPrefix(spec, "@") && strings.Count(spec, " ") < 4 {
		spec = "@every " + spec
	}
	if _, err := cron.ParseStandard(spec); err != nil {
		return "", apperr.New("api.errors.invalidInterval", "抓取间隔格式不正确，示例：30m、8h、@every 8h", nil)
	}
	if duration, ok := everyDuration(spec); ok && duration < time.Duration(MinIntervalMinutes)*time.Minute {
		return "", apperr.New("api.errors.intervalTooShort", fmt.Sprintf("抓取间隔不能小于 %d 分钟", MinIntervalMinutes), map[string]any{"min": MinIntervalMinutes})
	}
	return spec, nil
}

// everyDuration 解析 "@every 8h" 里的时长
func everyDuration(spec string) (time.Duration, bool) {
	if !strings.HasPrefix(spec, "@every ") {
		return 0, false
	}
	duration, err := time.ParseDuration(strings.TrimSpace(strings.TrimPrefix(spec, "@every ")))
	if err != nil {
		return 0, false
	}
	return duration, true
}

// NextRun 返回某个合法抓取间隔在 after 之后的下一次触发时间。
// 支持 "@every 8h"、简写 8h 与标准 5 段 cron 表达式。
func NextRun(interval string, after time.Time) (time.Time, error) {
	spec, err := NormalizeInterval(interval)
	if err != nil {
		return time.Time{}, err
	}
	schedule, err := cron.ParseStandard(spec)
	if err != nil {
		return time.Time{}, err
	}
	return schedule.Next(after), nil
}

func normalizeScope(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), ScopeAll) {
		return ScopeAll
	}
	return ScopeRead
}

func clamp(value, min, max int) int {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}
