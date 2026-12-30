package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"

	"rss-tracker-backend/internal/database"

	"gorm.io/gorm"
)

// 抓取任务相关错误
var (
	ErrFetchAlreadyRunning = errors.New("fetch already running")
	ErrFetchJobNotFound    = errors.New("fetch job not found")
	ErrFetchJobNotFailed   = errors.New("no failed feeds to retry")
	ErrFetchNoFeeds        = errors.New("no feeds to fetch")
)

const maxFetchJobs = 20

// FetchJobFeed 任务中单个订阅的进度
type FetchJobFeed struct {
	FeedID          uint   `json:"feed_id"`
	Title           string `json:"title"`
	URL             string `json:"url"`
	Status          string `json:"status"` // pending | running | succeeded | failed | skipped
	Reason          string `json:"reason,omitempty"`
	NewArticles     int    `json:"new_articles"`
	SkippedOld      int    `json:"skipped_old"`
	IgnoredArticles int    `json:"ignored_articles"`
	NotModified     bool   `json:"not_modified"`
	DurationMs      int64  `json:"duration_ms"`
	Error           string `json:"error,omitempty"`
	HTTPStatus      int    `json:"http_status,omitempty"`
}

// FetchJob 一次异步抓取任务的完整状态
type FetchJob struct {
	ID              string         `json:"id"`
	Status          string         `json:"status"` // running | completed | partial | failed
	Total           int            `json:"total"`
	Completed       int            `json:"completed"`
	Succeeded       int            `json:"succeeded"`
	Failed          int            `json:"failed"`
	NewArticles     int            `json:"new_articles"`
	SkippedOld      int            `json:"skipped_old"`
	IgnoredArticles int            `json:"ignored_articles"`
	SkippedBackoff  int            `json:"skipped_backoff"`
	SkippedPaused   int            `json:"skipped_paused"`
	SkippedNotDue   int            `json:"skipped_not_due"`
	TimedOut        bool           `json:"timed_out"`
	StartedAt       time.Time      `json:"started_at"`
	FinishedAt      *time.Time     `json:"finished_at,omitempty"`
	Feeds           []FetchJobFeed `json:"feeds"`
	FailedFeedIDs   []uint         `json:"failed_feed_ids,omitempty"`
}

// JobManager 管理异步抓取任务、订阅者与最近任务历史。
type JobManager struct {
	db   *gorm.DB
	opts func() FetchOptions

	mu        sync.Mutex
	jobs      map[string]*FetchJob
	order     []string
	subs      map[string]map[chan FetchJob]struct{}
	runningID string
}

// NewJobManager 创建任务管理器；opts 提供当前并发/保留天数等基础抓取参数。
func NewJobManager(db *gorm.DB, opts func() FetchOptions) *JobManager {
	if opts == nil {
		opts = func() FetchOptions { return FetchOptions{Concurrency: defaultConcurrency} }
	}
	return &JobManager{
		db:   db,
		opts: opts,
		jobs: make(map[string]*FetchJob),
		subs: make(map[string]map[chan FetchJob]struct{}),
	}
}

func newJobID() string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return time.Now().UTC().Format("20060102150405.000000000")
	}
	return hex.EncodeToString(buf)
}

func cloneJob(job *FetchJob) FetchJob {
	if job == nil {
		return FetchJob{}
	}
	cp := *job
	cp.Feeds = make([]FetchJobFeed, len(job.Feeds))
	copy(cp.Feeds, job.Feeds)
	if job.FailedFeedIDs != nil {
		cp.FailedFeedIDs = make([]uint, len(job.FailedFeedIDs))
		copy(cp.FailedFeedIDs, job.FailedFeedIDs)
	}
	if job.FinishedAt != nil {
		t := *job.FinishedAt
		cp.FinishedAt = &t
	}
	return cp
}

func (m *JobManager) notifyLocked(job *FetchJob, final bool) {
	snap := cloneJob(job)
	for ch := range m.subs[job.ID] {
		select {
		case ch <- snap:
		default:
		}
		if final {
			delete(m.subs[job.ID], ch)
			close(ch)
		}
	}
	if final {
		delete(m.subs, job.ID)
	}
}

func (m *JobManager) updateJob(id string, fn func(job *FetchJob), final bool) {
	m.mu.Lock()
	job, ok := m.jobs[id]
	if !ok {
		m.mu.Unlock()
		return
	}
	fn(job)
	m.notifyLocked(job, final)
	m.mu.Unlock()
}

func (m *JobManager) pruneJobsLocked() {
	if len(m.order) <= maxFetchJobs {
		return
	}
	keep := make([]string, 0, len(m.order))
	excess := len(m.order) - maxFetchJobs
	for _, id := range m.order {
		if excess > 0 {
			if job, ok := m.jobs[id]; ok && job.Status != "running" {
				delete(m.jobs, id)
				excess--
				continue
			}
		}
		keep = append(keep, id)
	}
	m.order = keep
}

// Start 启动一轮异步抓取。feeds 为空返回 ErrFetchNoFeeds；已有抓取运行返回 ErrFetchAlreadyRunning。
func (m *JobManager) Start(feeds []database.Feed, opts FetchOptions, timeout time.Duration) (*FetchJob, error) {
	if len(feeds) == 0 {
		return nil, ErrFetchNoFeeds
	}
	if !tryLockFetchRound() {
		return nil, ErrFetchAlreadyRunning
	}
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	id := newJobID()
	now := time.Now().UTC()
	job := &FetchJob{
		ID:        id,
		Status:    "running",
		Total:     len(feeds),
		StartedAt: now,
		Feeds:     make([]FetchJobFeed, 0, len(feeds)),
	}
	for _, f := range feeds {
		job.Feeds = append(job.Feeds, FetchJobFeed{
			FeedID: f.ID,
			Title:  f.ResolveDisplayTitle(),
			URL:    f.URL,
			Status: "pending",
		})
	}
	m.mu.Lock()
	m.jobs[id] = job
	m.runningID = id
	m.order = append(m.order, id)
	m.pruneJobsLocked()
	snap := cloneJob(job)
	m.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	go func() {
		defer cancel()
		defer unlockFetchRound()
		hooks := FetchHooks{
			OnSkip: func(feed database.Feed, reason string) {
				m.updateJob(id, func(j *FetchJob) {
					for i := range j.Feeds {
						if j.Feeds[i].FeedID == feed.ID {
							j.Feeds[i].Status = "skipped"
							j.Feeds[i].Reason = reason
							break
						}
					}
					if j.Completed < j.Total {
						j.Completed++
					}
					switch reason {
					case "paused":
						j.SkippedPaused++
					case "backoff":
						j.SkippedBackoff++
					case "not_due":
						j.SkippedNotDue++
					}
				}, false)
			},
			OnStart: func(feed database.Feed) {
				m.updateJob(id, func(j *FetchJob) {
					for i := range j.Feeds {
						if j.Feeds[i].FeedID == feed.ID {
							j.Feeds[i].Status = "running"
							break
						}
					}
				}, false)
			},
			OnFinish: func(feed database.Feed, res *FetchResult) {
				m.updateJob(id, func(j *FetchJob) {
					idx := -1
					for i := range j.Feeds {
						if j.Feeds[i].FeedID == feed.ID {
							idx = i
							break
						}
					}
					if idx < 0 {
						return
					}
					if res == nil {
						res = &FetchResult{FeedID: feed.ID, Err: errors.New("抓取未返回结果")}
					}
					item := &j.Feeds[idx]
					item.NewArticles = res.NewArticles
					item.SkippedOld = res.Skipped
					item.IgnoredArticles = res.Ignored
					item.NotModified = res.NotModified
					item.DurationMs = res.Duration.Milliseconds()
					item.HTTPStatus = res.StatusCode
					if res.Err != nil {
						item.Status = "failed"
						errText := res.Err.Error()
						if len(errText) > 500 {
							errText = errText[:500]
						}
						item.Error = errText
						j.Failed++
						j.FailedFeedIDs = append(j.FailedFeedIDs, feed.ID)
					} else {
						item.Status = "succeeded"
						j.Succeeded++
						j.NewArticles += res.NewArticles
						j.SkippedOld += res.Skipped
						j.IgnoredArticles += res.Ignored
					}
					if j.Completed < j.Total {
						j.Completed++
					}
				}, false)
			},
		}
		summary := fetchAllLocked(ctx, m.db, feeds, opts, hooks)
		m.finishJob(id, summary, ctx.Err() != nil)
	}()
	return &snap, nil
}

func (m *JobManager) finishJob(id string, summary FetchSummary, ctxTimedOut bool) {
	now := time.Now().UTC()
	m.updateJob(id, func(j *FetchJob) {
		j.Total = summary.Total
		j.Completed = summary.Total
		j.Succeeded = summary.Succeeded
		j.Failed = summary.Failed
		j.NewArticles = summary.NewArticles
		j.SkippedOld = summary.SkippedOld
		j.IgnoredArticles = summary.IgnoredArticles
		j.SkippedBackoff = summary.SkippedBackoff
		j.SkippedPaused = summary.SkippedPaused
		j.SkippedNotDue = summary.SkippedNotDue
		j.TimedOut = summary.TimedOut || ctxTimedOut
		j.FinishedAt = &now
		if j.Failed == 0 && !j.TimedOut {
			j.Status = "completed"
		} else if j.Succeeded == 0 && j.Failed > 0 {
			j.Status = "failed"
		} else {
			j.Status = "partial"
		}
		// 保持 failed_feed_ids 与 feeds 中失败项一致
		failedIDs := make([]uint, 0)
		for i := range j.Feeds {
			if j.Feeds[i].Status == "failed" {
				failedIDs = append(failedIDs, j.Feeds[i].FeedID)
			} else if j.Feeds[i].Status == "pending" {
				j.Feeds[i].Status = "skipped"
				j.Feeds[i].Reason = "canceled"
			}
		}
		if len(failedIDs) > 0 {
			j.FailedFeedIDs = failedIDs
		} else {
			j.FailedFeedIDs = nil
		}
	}, true)
	m.mu.Lock()
	if m.runningID == id {
		m.runningID = ""
	}
	m.mu.Unlock()
}

// Get 返回任务快照
func (m *JobManager) Get(id string) (FetchJob, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	job, ok := m.jobs[id]
	if !ok {
		return FetchJob{}, false
	}
	return cloneJob(job), true
}

// Current 返回当前运行的抓取任务（没有时返回 false）
func (m *JobManager) Current() (FetchJob, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.runningID == "" {
		return FetchJob{}, false
	}
	job, ok := m.jobs[m.runningID]
	if !ok {
		return FetchJob{}, false
	}
	return cloneJob(job), true
}

// List 返回最近的任务（新的在前）
func (m *JobManager) List() []FetchJob {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]FetchJob, 0, len(m.order))
	for i := len(m.order) - 1; i >= 0; i-- {
		if job, ok := m.jobs[m.order[i]]; ok {
			out = append(out, cloneJob(job))
		}
	}
	return out
}

// LastFinished 返回最近一次已结束的任务（用于刷新后展示上次结果）
func (m *JobManager) LastFinished() (FetchJob, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := len(m.order) - 1; i >= 0; i-- {
		if job, ok := m.jobs[m.order[i]]; ok && job.Status != "running" {
			return cloneJob(job), true
		}
	}
	return FetchJob{}, false
}

// Subscribe 订阅任务更新；任务已结束时返回已关闭的通道。
func (m *JobManager) Subscribe(id string) (FetchJob, <-chan FetchJob, func(), error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	job, ok := m.jobs[id]
	if !ok {
		return FetchJob{}, nil, nil, ErrFetchJobNotFound
	}
	snap := cloneJob(job)
	ch := make(chan FetchJob, 16)
	if job.Status != "running" {
		close(ch)
		return snap, ch, func() {}, nil
	}
	if m.subs[id] == nil {
		m.subs[id] = make(map[chan FetchJob]struct{})
	}
	m.subs[id][ch] = struct{}{}
	cancel := func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if s, ok := m.subs[id]; ok {
			if _, exists := s[ch]; exists {
				delete(s, ch)
				close(ch)
			}
			if len(s) == 0 {
				delete(m.subs, id)
			}
		}
	}
	return snap, ch, cancel, nil
}

// RetryFailed 用失败订阅发起一轮新的异步抓取。
func (m *JobManager) RetryFailed(jobID string, timeout time.Duration) (*FetchJob, error) {
	job, ok := m.Get(jobID)
	if !ok {
		return nil, ErrFetchJobNotFound
	}
	if job.Status == "running" {
		return nil, ErrFetchAlreadyRunning
	}
	ids := make([]uint, 0)
	for _, f := range job.Feeds {
		if f.Status == "failed" {
			ids = append(ids, f.FeedID)
		}
	}
	for _, id := range job.FailedFeedIDs {
		found := false
		for _, existing := range ids {
			if existing == id {
				found = true
				break
			}
		}
		if !found {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil, ErrFetchJobNotFailed
	}
	var feeds []database.Feed
	if err := m.db.Where("id IN ?", ids).Order("id asc").Find(&feeds).Error; err != nil {
		return nil, err
	}
	if len(feeds) == 0 {
		return nil, ErrFetchNoFeeds
	}
	opts := m.opts()
	opts.IgnoreBackoff = true
	opts.IncludePaused = true
	opts.RespectSchedule = false
	return m.Start(feeds, opts, timeout)
}

// FetchSummaryFromJob 生成任务对应的抓取汇总（用于同步/日志兼容）
func FetchSummaryFromJob(job FetchJob) FetchSummary {
	return FetchSummary{
		Total:           job.Total,
		Succeeded:       job.Succeeded,
		Failed:          job.Failed,
		NewArticles:     job.NewArticles,
		SkippedOld:      job.SkippedOld,
		IgnoredArticles: job.IgnoredArticles,
		SkippedBackoff:  job.SkippedBackoff,
		SkippedPaused:   job.SkippedPaused,
		SkippedNotDue:   job.SkippedNotDue,
		TimedOut:        job.TimedOut,
	}
}

// FetchSummaryString 用于日志展示
func FetchSummaryString(job FetchJob) string {
	parts := []string{}
	if job.Failed > 0 {
		parts = append(parts, "失败 "+itoa(job.Failed))
	}
	if job.SkippedPaused > 0 {
		parts = append(parts, "暂停跳过 "+itoa(job.SkippedPaused))
	}
	if job.SkippedNotDue > 0 {
		parts = append(parts, "未到期 "+itoa(job.SkippedNotDue))
	}
	return strings.Join(parts, "，")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	buf := make([]byte, 0, 12)
	for n > 0 {
		buf = append([]byte{byte('0' + n%10)}, buf...)
		n /= 10
	}
	if neg {
		return "-" + string(buf)
	}
	return string(buf)
}
