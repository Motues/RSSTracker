package timer

import (
	"context"
	"fmt"
	"rss-tracker-backend/internal/database"
	"rss-tracker-backend/internal/service"
	"rss-tracker-backend/internal/settings"
	"rss-tracker-backend/utils"
	"sync"
	"time"

	"github.com/robfig/cron/v3"
	"gorm.io/gorm"
)

// Scheduler 定时任务：定期抓取 + 定期清理历史文章。
// 抓取间隔支持运行时修改（改完立即重排，无需重启）。
type Scheduler struct {
	db              *gorm.DB
	store           *settings.Store
	cron            *cron.Cron
	cleanupInterval time.Duration
	jobs            *service.JobManager

	mu           sync.Mutex
	fetchEntryID cron.EntryID
	started      bool
}

// SetJobManager 注入异步任务管理器，让定时抓取也出现在任务进度面板中。
func (s *Scheduler) SetJobManager(jobs *service.JobManager) {
	s.jobs = jobs
}

// NewScheduler 创建调度器（cleanupIntervalMinutes <= 0 时清理任务按 12 小时执行）
func NewScheduler(db *gorm.DB, store *settings.Store, cleanupIntervalMinutes int) *Scheduler {
	if cleanupIntervalMinutes <= 0 {
		cleanupIntervalMinutes = 720
	}
	return &Scheduler{
		db:              db,
		store:           store,
		cron:            cron.New(),
		cleanupInterval: time.Duration(cleanupIntervalMinutes) * time.Minute,
	}
}

// Start 注册并启动定时任务
func (s *Scheduler) Start() error {
	current := s.store.Get()

	// 每分钟检查一次是否有到期订阅；每个订阅按自身覆盖间隔或全局抓取间隔判断是否到期。
	entryID, err := s.cron.AddFunc("@every 1m", s.runFetch)
	if err != nil {
		return fmt.Errorf("注册抓取任务失败: %w", err)
	}
	s.fetchEntryID = entryID

	// 清理任务固定间隔轮询，实际保留策略每次执行时从设置里读，
	// 这样把保留天数改成 0（关闭）之后不用重启也能停掉清理
	if _, err := s.cron.AddFunc(fmt.Sprintf("@every %s", s.cleanupInterval), s.runCleanup); err != nil {
		utils.Warnf("清理任务注册失败: %v", err)
	}

	s.cron.Start()
	s.started = true
	utils.Infof("[Cron] 定时任务已启动（默认抓取间隔 %s，按分钟检查到期订阅，清理间隔 %s，保留 %d 天，范围 %s，并发 %d）",
		current.FetchInterval, s.cleanupInterval, current.RetentionDays, current.RetentionScope, current.FetchConcurrency)

	// 启动时先清理一次，避免长期未重启导致数据堆积
	go func() {
		time.Sleep(30 * time.Second)
		s.runCleanup()
	}()

	return nil
}

// UpdateFetchInterval 重排抓取任务，返回归一化后的表达式
func (s *Scheduler) UpdateFetchInterval(interval string) error {
	spec, err := settings.NormalizeInterval(interval)
	if err != nil {
		return err
	}
	utils.Infof("[Cron] 抓取间隔已更新为 %s", spec)
	return nil
}

// Stop 停止调度器
func (s *Scheduler) Stop() {
	if s.cron == nil {
		return
	}
	ctx := s.cron.Stop()
	// 等待正在执行的抓取/清理收尾，避免数据库在任务仍写入时被关闭
	select {
	case <-ctx.Done():
	case <-time.After(10 * time.Second):
		utils.Warnf("[Cron] 等待定时任务收尾超时（10s）")
	}
}

// runFetch 每分钟检查到期订阅并触发一轮抓取，参数每次执行时从设置里读。
func (s *Scheduler) runFetch() {
	current := s.store.Get()

	var feeds []database.Feed
	if err := s.db.Find(&feeds).Error; err != nil {
		utils.Errorf("[Cron] 读取订阅源失败: %v", err)
		return
	}
	due := service.SelectDueFeeds(feeds, current.FetchInterval, time.Now().UTC())
	if len(due) == 0 {
		return
	}

	utils.Infof("[Cron] 开始定时抓取 %d 个到期订阅源（并发 %d）...", len(due), current.FetchConcurrency)
	opts := service.FetchOptions{
		Concurrency:     current.FetchConcurrency,
		RetentionDays:   current.RetentionDays,
		DefaultInterval: current.FetchInterval,
	}
	if s.jobs != nil {
		if _, err := s.jobs.Start(due, opts, 30*time.Minute); err != nil {
			if err == service.ErrFetchAlreadyRunning {
				utils.Warnf("[Cron] 已有刷新任务在进行中，跳过本轮定时抓取")
			} else {
				utils.Errorf("[Cron] 启动定时抓取任务失败: %v", err)
			}
		}
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	summary := service.FetchAll(ctx, s.db, due, opts)
	if summary.AlreadyRunning {
		utils.Warnf("[Cron] 已有刷新任务在进行中，跳过本轮定时抓取")
		return
	}
	utils.Infof("[Cron] 抓取完成：成功 %d / 失败 %d，新增 %d 篇，跳过超期 %d 篇，退避跳过 %d 篇",
		summary.Succeeded, summary.Failed, summary.NewArticles, summary.SkippedOld, summary.SkippedBackoff)
}

// runCleanup 执行一轮历史文章清理
func (s *Scheduler) runCleanup() {
	// 定时批量校准未读数，替代 GET 接口里的写操作
	if err := service.RecalibrateUnreadCounts(s.db); err != nil {
		utils.Warnf("[Cron] 校准未读计数失败: %v", err)
	}

	current := s.store.Get()
	if _, err := service.CleanupWithPolicies(s.db, current.RetentionDays, current.RetentionScope); err != nil {
		utils.Errorf("[Cron] 清理历史文章失败: %v", err)
	}
}
