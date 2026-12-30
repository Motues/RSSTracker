package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"rss-tracker-backend/internal/database"
	"rss-tracker-backend/internal/service"
	"time"

	"github.com/gin-gonic/gin"
)

const asyncFetchTimeout = 10 * time.Minute

// StartFetchJob 异步触发一轮抓取并立即返回任务 ID。
// 请求体可选 { "feed_ids": [1,2] } 指定订阅；不传则刷新全部未暂停订阅。
func (h *Handler) StartFetchJob(c *gin.Context) {
	if h.Jobs == nil {
		fail(c, http.StatusInternalServerError, "异步抓取未初始化", "api.errors.internal", nil)
		return
	}
	var body struct {
		FeedIDs []uint `json:"feed_ids"`
	}
	if c.Request.Body != nil {
		if err := c.ShouldBindJSON(&body); err != nil && !errors.Is(err, io.EOF) {
			fail(c, http.StatusBadRequest, "请求格式不正确", "api.errors.invalidRequest", nil)
			return
		}
	}

	var feeds []database.Feed
	if len(body.FeedIDs) > 0 {
		if err := h.DB.Where("id IN ?", body.FeedIDs).Order("id asc").Find(&feeds).Error; err != nil {
			fail(c, http.StatusInternalServerError, "读取订阅失败", "api.errors.readFeedsFailed", nil)
			return
		}
		if len(feeds) == 0 {
			fail(c, http.StatusNotFound, "订阅不存在", "api.errors.feedNotFound", nil)
			return
		}
	} else {
		if err := h.DB.Order("id asc").Find(&feeds).Error; err != nil {
			fail(c, http.StatusInternalServerError, "读取订阅失败", "api.errors.readFeedsFailed", nil)
			return
		}
	}
	if len(feeds) == 0 {
		c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "暂无订阅源", "data": gin.H{"job": nil}}, "api.fetch.noFeeds", nil))
		return
	}

	opts := h.fetchOptions()
	opts.IgnoreBackoff = true
	opts.RespectSchedule = false
	// 显式指定的订阅（重试/单源刷新）即使被暂停也执行；全量刷新跳过暂停订阅
	opts.IncludePaused = len(body.FeedIDs) > 0

	job, err := h.Jobs.Start(feeds, opts, asyncFetchTimeout)
	if err != nil {
		if errors.Is(err, service.ErrFetchAlreadyRunning) {
			fail(c, http.StatusConflict, "已有刷新任务在进行中，请稍后再试", "api.fetch.alreadyRunning", nil)
			return
		}
		fail(c, http.StatusInternalServerError, "启动刷新任务失败", "api.errors.operationFailed", nil)
		return
	}
	c.JSON(http.StatusOK, withMessage(gin.H{
		"code":    200,
		"message": "刷新任务已开始",
		"data": gin.H{
			"job_id": job.ID,
			"job":    job,
		},
	}, "api.fetch.started", nil))
}

// GetCurrentFetchJob 返回当前运行中的任务以及最近一次结束的任务。
func (h *Handler) GetCurrentFetchJob(c *gin.Context) {
	if h.Jobs == nil {
		c.JSON(http.StatusOK, gin.H{"code": 200, "data": gin.H{"job": nil, "last": nil}})
		return
	}
	var current any
	if job, ok := h.Jobs.Current(); ok {
		current = job
	}
	var last any
	if job, ok := h.Jobs.LastFinished(); ok {
		last = job
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": gin.H{"job": current, "last": last}})
}

// ListFetchJobs 返回最近任务列表。
func (h *Handler) ListFetchJobs(c *gin.Context) {
	if h.Jobs == nil {
		c.JSON(http.StatusOK, gin.H{"code": 200, "data": gin.H{"jobs": []service.FetchJob{}}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": gin.H{"jobs": h.Jobs.List()}})
}

// GetFetchJob 返回单个任务状态。
func (h *Handler) GetFetchJob(c *gin.Context) {
	if h.Jobs == nil {
		fail(c, http.StatusNotFound, "刷新任务不存在", "api.fetch.jobNotFound", nil)
		return
	}
	job, ok := h.Jobs.Get(c.Param("id"))
	if !ok {
		fail(c, http.StatusNotFound, "刷新任务不存在", "api.fetch.jobNotFound", nil)
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": job})
}

// StreamFetchJobEvents 通过 SSE 推送刷新任务实时进度。
func (h *Handler) StreamFetchJobEvents(c *gin.Context) {
	if h.Jobs == nil {
		fail(c, http.StatusNotFound, "刷新任务不存在", "api.fetch.jobNotFound", nil)
		return
	}
	id := c.Param("id")
	snapshot, ch, cancel, err := h.Jobs.Subscribe(id)
	if err != nil {
		fail(c, http.StatusNotFound, "刷新任务不存在", "api.fetch.jobNotFound", nil)
		return
	}
	defer cancel()

	c.Writer.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	c.Writer.Header().Set("Cache-Control", "no-cache, no-transform")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("X-Accel-Buffering", "no")
	c.Writer.WriteHeader(http.StatusOK)
	flusher, _ := c.Writer.(http.Flusher)
	writeEvent := func(job service.FetchJob) bool {
		data, err := json.Marshal(job)
		if err != nil {
			return false
		}
		if _, err := fmt.Fprintf(c.Writer, "event: progress\ndata: %s\n\n", data); err != nil {
			return false
		}
		if flusher != nil {
			flusher.Flush()
		}
		return true
	}
	if !writeEvent(snapshot) {
		return
	}
	if snapshot.Status != "running" {
		return
	}

	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-c.Request.Context().Done():
			return
		case job, ok := <-ch:
			if !ok {
				if final, found := h.Jobs.Get(id); found {
					writeEvent(final)
				}
				return
			}
			if !writeEvent(job) {
				return
			}
			if job.Status != "running" {
				return
			}
		case <-ticker.C:
			if _, err := fmt.Fprint(c.Writer, ": ping\n\n"); err != nil {
				return
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
	}
}

// RetryFetchJob 针对失败订阅重新发起一轮异步抓取。
func (h *Handler) RetryFetchJob(c *gin.Context) {
	if h.Jobs == nil {
		fail(c, http.StatusNotFound, "刷新任务不存在", "api.fetch.jobNotFound", nil)
		return
	}
	job, err := h.Jobs.RetryFailed(c.Param("id"), asyncFetchTimeout)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrFetchJobNotFound):
			fail(c, http.StatusNotFound, "刷新任务不存在", "api.fetch.jobNotFound", nil)
		case errors.Is(err, service.ErrFetchAlreadyRunning):
			fail(c, http.StatusConflict, "已有刷新任务在进行中，请稍后再试", "api.fetch.alreadyRunning", nil)
		case errors.Is(err, service.ErrFetchJobNotFailed):
			fail(c, http.StatusBadRequest, "没有需要重试的失败订阅", "api.fetch.noFailedFeeds", nil)
		case errors.Is(err, service.ErrFetchNoFeeds):
			fail(c, http.StatusBadRequest, "没有可重试的订阅", "api.fetch.noFeeds", nil)
		default:
			fail(c, http.StatusInternalServerError, "重试刷新任务失败", "api.errors.operationFailed", nil)
		}
		return
	}
	c.JSON(http.StatusOK, withMessage(gin.H{
		"code":    200,
		"message": "已重新开始刷新失败订阅",
		"data": gin.H{
			"job_id": job.ID,
			"job":    job,
		},
	}, "api.fetch.retried", nil))
}
