package handler

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"rss-tracker-backend/internal/database"
	"rss-tracker-backend/internal/service"
	"rss-tracker-backend/internal/settings"
	"rss-tracker-backend/utils"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// maxOPMLBytes OPML 上传文件大小上限（2MB）。
const maxOPMLBytes = 2 << 20

// OPML 解析结构
type opmlOutline struct {
	XMLName  xml.Name      `xml:"outline"`
	Type     string        `xml:"type,attr"`
	Text     string        `xml:"text,attr"`
	Title    string        `xml:"title,attr"`
	XMLURL   string        `xml:"xmlUrl,attr"`
	Outlines []opmlOutline `xml:"outline"`
}

type opmlBody struct {
	Outlines []opmlOutline `xml:"outline"`
}

type opmlDoc struct {
	Version string `xml:"version,attr"`
	Head    struct {
		Title string `xml:"title"`
	} `xml:"head"`
	Body opmlBody `xml:"body"`
}

func xmlEscape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, `"`, "&quot;")
	return s
}

// outlineLabel 取 outline 的显示名称
func outlineLabel(o opmlOutline) string {
	if strings.TrimSpace(o.Text) != "" {
		return strings.TrimSpace(o.Text)
	}
	return strings.TrimSpace(o.Title)
}

// ExportFeeds 导出 OPML，保留分组层级
func (h *Handler) ExportFeeds(c *gin.Context) {
	var feeds []database.Feed
	h.DB.Order("folder_id is null desc").Order("sort_order asc").Order("id asc").Find(&feeds)

	var folders []database.Folder
	h.DB.Order("sort_order asc").Order("id asc").Find(&folders)

	grouped := map[uint][]database.Feed{}
	var ungrouped []database.Feed
	for _, f := range feeds {
		if f.FolderID == nil {
			ungrouped = append(ungrouped, f)
			continue
		}
		grouped[*f.FolderID] = append(grouped[*f.FolderID], f)
	}

	var buf strings.Builder
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<opml version="2.0">
  <head>
    <title>RSS Subscriptions</title>
  </head>
  <body>`)

	writeFeedOutline := func(f database.Feed, indent string) {
		title := xmlEscape(f.ResolveDisplayTitle())
		url := xmlEscape(f.URL)
		buf.WriteString(fmt.Sprintf("\n%s<outline text=\"%s\" title=\"%s\" type=\"rss\" xmlUrl=\"%s\"/>", indent, title, title, url))
	}

	for _, folder := range folders {
		items := grouped[folder.ID]
		if len(items) == 0 {
			continue
		}
		name := xmlEscape(folder.Name)
		buf.WriteString(fmt.Sprintf("\n    <outline text=\"%s\" title=\"%s\">", name, name))
		for _, f := range items {
			writeFeedOutline(f, "      ")
		}
		buf.WriteString("\n    </outline>")
	}

	for _, f := range ungrouped {
		writeFeedOutline(f, "    ")
	}

	buf.WriteString(`
  </body>
</opml>`)

	c.Header("Content-Type", "application/xml; charset=utf-8")
	c.Header("Content-Disposition", "attachment; filename=rss-subscriptions.opml")
	c.String(http.StatusOK, buf.String())
}

// collectOpmlFeeds 递归收集 OPML 中的订阅链接及其所属分组路径
type opmlFeedEntry struct {
	Title  string
	URL    string
	Folder string
}

func collectOpmlFeeds(outlines []opmlOutline, path []string) []opmlFeedEntry {
	var entries []opmlFeedEntry
	for _, o := range outlines {
		url := strings.TrimSpace(o.XMLURL)
		if url != "" {
			entries = append(entries, opmlFeedEntry{Title: outlineLabel(o), URL: url, Folder: strings.Join(path, " / ")})
		}
		if len(o.Outlines) > 0 {
			// 有子节点且自身不是订阅 → 视为分组，层级用 “父 / 子” 形式保留在分组名里
			label := outlineLabel(o)
			childPath := path
			if url == "" && label != "" {
				childPath = append(append([]string{}, path...), label)
			}
			entries = append(entries, collectOpmlFeeds(o.Outlines, childPath)...)
		}
	}
	return entries
}

// loadOPMLDocument 读取并解析上传的 OPML 文件；出错时已写入响应并返回 ok=false。
func loadOPMLDocument(c *gin.Context) ([]opmlFeedEntry, bool) {
	// 限制请求体大小，避免超大文件直接读入/落盘
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxOPMLBytes+64<<10)
	file, err := c.FormFile("file")
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) || strings.Contains(err.Error(), "request body too large") {
			fail(c, http.StatusBadRequest, "OPML 文件过大", "api.errors.fileTooLarge", map[string]any{"max_mb": maxOPMLBytes >> 20})
			return nil, false
		}
		fail(c, http.StatusBadRequest, "请上传 OPML 文件", "api.errors.uploadOpmlRequired", nil)
		return nil, false
	}
	if file.Size > maxOPMLBytes {
		fail(c, http.StatusBadRequest, "OPML 文件过大", "api.errors.fileTooLarge", map[string]any{"max_mb": maxOPMLBytes >> 20})
		return nil, false
	}

	f, err := file.Open()
	if err != nil {
		fail(c, http.StatusBadRequest, "无法读取文件", "api.errors.readFileFailed", nil)
		return nil, false
	}
	defer f.Close()

	var doc opmlDoc
	if err := xml.NewDecoder(f).Decode(&doc); err != nil {
		fail(c, http.StatusBadRequest, "OPML 格式解析失败", "api.errors.opmlParseFailed", nil)
		return nil, false
	}

	entries := collectOpmlFeeds(doc.Body.Outlines, nil)
	if len(entries) == 0 {
		fail(c, http.StatusBadRequest, "未找到 RSS 订阅链接", "api.errors.noFeedLinksFound", nil)
		return nil, false
	}
	return entries, true
}

type opmlPreviewEntry struct {
	Index           int    `json:"index"`
	Title           string `json:"title"`
	URL             string `json:"url"`
	NormalizedURL   string `json:"normalized_url,omitempty"`
	Folder          string `json:"folder"`
	Status          string `json:"status"` // new | duplicate | invalid
	ExistingID      *uint  `json:"existing_id,omitempty"`
	DuplicateInFile bool   `json:"duplicate_in_file,omitempty"`
	Error           string `json:"error,omitempty"`
}

// PreviewImportFeeds 解析 OPML 并返回导入预览，不写入数据库。
func (h *Handler) PreviewImportFeeds(c *gin.Context) {
	entries, ok := loadOPMLDocument(c)
	if !ok {
		return
	}

	var existingFeeds []database.Feed
	urls := make([]string, 0, len(entries))
	normalized := make([]string, len(entries))
	normalizeErrors := make([]string, len(entries))
	for i, entry := range entries {
		u, err := service.NormalizeFeedURL(entry.URL)
		if err != nil {
			normalizeErrors[i] = err.Error()
			continue
		}
		normalized[i] = u
		urls = append(urls, u)
	}
	if len(urls) > 0 {
		h.DB.Where("url IN ?", urls).Find(&existingFeeds)
	}
	existingByURL := make(map[string]uint, len(existingFeeds))
	for _, f := range existingFeeds {
		existingByURL[f.URL] = f.ID
	}

	var existingFolders []database.Folder
	h.DB.Find(&existingFolders)
	folderKnown := make(map[string]bool, len(existingFolders))
	for _, f := range existingFolders {
		folderKnown[f.Name] = true
	}

	preview := make([]opmlPreviewEntry, 0, len(entries))
	seenURL := make(map[string]bool)
	newFolders := make(map[string]bool)
	counts := map[string]int{"new": 0, "duplicate": 0, "invalid": 0}
	for i, entry := range entries {
		item := opmlPreviewEntry{
			Index:  i,
			Title:  entry.Title,
			URL:    entry.URL,
			Folder: entry.Folder,
		}
		if item.Title == "" {
			item.Title = entry.URL
		}
		if normalizeErrors[i] != "" {
			item.Status = "invalid"
			item.Error = normalizeErrors[i]
			counts["invalid"]++
			preview = append(preview, item)
			continue
		}
		u := normalized[i]
		item.URL = u
		item.NormalizedURL = u
		if existingID, exists := existingByURL[u]; exists {
			id := existingID
			item.Status = "duplicate"
			item.ExistingID = &id
			counts["duplicate"]++
			preview = append(preview, item)
			continue
		}
		if seenURL[u] {
			item.Status = "duplicate"
			item.DuplicateInFile = true
			counts["duplicate"]++
			preview = append(preview, item)
			continue
		}
		seenURL[u] = true
		item.Status = "new"
		counts["new"]++
		if entry.Folder != "" && !folderKnown[entry.Folder] {
			newFolders[entry.Folder] = true
		}
		preview = append(preview, item)
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 200,
		"data": gin.H{
			"entries": preview,
			"summary": gin.H{
				"total":       len(preview),
				"new":         counts["new"],
				"duplicate":   counts["duplicate"],
				"invalid":     counts["invalid"],
				"new_folders": len(newFolders),
			},
		},
	})
}

// ImportFeeds 导入 OPML。支持 selected（选中索引数组 JSON）、auto_discover 与 fetch_mode（background/none/sync）。
func (h *Handler) ImportFeeds(c *gin.Context) {
	entries, ok := loadOPMLDocument(c)
	if !ok {
		return
	}

	selectedRaw := strings.TrimSpace(c.PostForm("selected"))
	var selectedSet map[int]bool
	if selectedRaw != "" {
		var indices []int
		if err := json.Unmarshal([]byte(selectedRaw), &indices); err != nil {
			fail(c, http.StatusBadRequest, "选中的导入项格式不正确", "api.errors.invalidSelection", nil)
			return
		}
		selectedSet = make(map[int]bool, len(indices))
		for _, idx := range indices {
			if idx < 0 || idx >= len(entries) {
				fail(c, http.StatusBadRequest, "选中的导入项超出范围", "api.errors.invalidSelection", nil)
				return
			}
			selectedSet[idx] = true
		}
	}

	autoDiscover := false
	if raw := strings.TrimSpace(c.PostForm("auto_discover")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			fail(c, http.StatusBadRequest, "auto_discover 参数不合法", "api.errors.invalidRequest", nil)
			return
		}
		autoDiscover = parsed
	}
	fetchMode := strings.ToLower(strings.TrimSpace(c.PostForm("fetch_mode")))
	if fetchMode == "" {
		fetchMode = "background"
	}
	if fetchMode != "background" && fetchMode != "none" && fetchMode != "sync" {
		fail(c, http.StatusBadRequest, "fetch_mode 参数不合法", "api.errors.invalidRequest", nil)
		return
	}

	folderIDByName := map[string]uint{}
	var (
		imported    int
		skipped     int
		invalid     int
		notSelected int
		newFeeds    []database.Feed
		folderSet   = map[string]bool{}
	)

	err := h.DB.Transaction(func(tx *gorm.DB) error {
		for i, entry := range entries {
			if selectedSet != nil && !selectedSet[i] {
				notSelected++
				continue
			}
			normalizedURL, normalizeErr := service.NormalizeFeedURL(entry.URL)
			if normalizeErr != nil {
				invalid++
				skipped++
				utils.Warnf("[OPML] 跳过非法订阅链接 %q: %v", entry.URL, normalizeErr)
				continue
			}
			if autoDiscover {
				discoveredURL, _, discoverErr := service.DiscoverFeedURL(normalizedURL)
				if discoverErr != nil {
					invalid++
					skipped++
					utils.Warnf("[OPML] 自动发现订阅失败 %q: %v", entry.URL, discoverErr)
					continue
				}
				normalizedURL = discoveredURL
			}
			entry.URL = normalizedURL
			var folderID *uint
			if entry.Folder != "" {
				id, ok := folderIDByName[entry.Folder]
				if !ok {
					var existing database.Folder
					if err := tx.Where("name = ?", entry.Folder).First(&existing).Error; err == nil {
						id = existing.ID
					} else {
						var maxOrder int
						tx.Model(&database.Folder{}).Select("COALESCE(MAX(sort_order), 0)").Scan(&maxOrder)
						folder := database.Folder{Name: entry.Folder, SortOrder: maxOrder + 1}
						if err := tx.Create(&folder).Error; err != nil {
							return err
						}
						id = folder.ID
						folderSet[entry.Folder] = true
					}
					folderIDByName[entry.Folder] = id
				}
				folderID = &id
			}

			var count int64
			if err := tx.Model(&database.Feed{}).Where("url = ?", entry.URL).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				skipped++
				continue
			}

			var maxOrder int
			orderQuery := tx.Model(&database.Feed{})
			if folderID == nil {
				orderQuery = orderQuery.Where("folder_id IS NULL")
			} else {
				orderQuery = orderQuery.Where("folder_id = ?", *folderID)
			}
			orderQuery.Select("COALESCE(MAX(sort_order), 0)").Scan(&maxOrder)

			feed := database.Feed{URL: entry.URL, FolderID: folderID, SortOrder: maxOrder + 1}
			if err := tx.Create(&feed).Error; err != nil {
				skipped++
				continue
			}
			newFeeds = append(newFeeds, feed)
			imported++
		}
		return nil
	})
	if err != nil {
		fail(c, http.StatusInternalServerError, "导入失败: "+err.Error(), "api.errors.importFailed", map[string]any{"detail": err.Error()})
		return
	}

	fetchStarted := false
	jobID := ""
	var syncSummary *service.FetchSummary
	if len(newFeeds) > 0 {
		switch fetchMode {
		case "background":
			opts := h.fetchOptions()
			opts.IgnoreBackoff = true
			opts.IncludePaused = true
			opts.RespectSchedule = false
			if h.Jobs != nil {
				if job, err := h.Jobs.Start(newFeeds, opts, 10*time.Minute); err == nil {
					fetchStarted = true
					jobID = job.ID
				} else if !errors.Is(err, service.ErrFetchAlreadyRunning) {
					utils.Warnf("[OPML] 启动后台抓取失败: %v", err)
				}
			} else {
				go func(feeds []database.Feed) {
					ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
					defer cancel()
					service.FetchAll(ctx, h.DB, feeds, opts)
				}(newFeeds)
				fetchStarted = true
			}
		case "sync":
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			opts := h.fetchOptions()
			opts.IgnoreBackoff = true
			opts.IncludePaused = true
			opts.RespectSchedule = false
			summary := service.FetchAll(ctx, h.DB, newFeeds, opts)
			syncSummary = &summary
			fetchStarted = !summary.AlreadyRunning
		case "none":
			// 不立即抓取：把下次抓取时间推到下一个调度周期，避免每分钟的到期检查立刻抓取
			now := time.Now().UTC()
			nextRun, err := settings.NextRun(h.currentSettings().FetchInterval, now)
			if err != nil || !nextRun.After(now) {
				nextRun = now.Add(8 * time.Hour)
			}
			ids := make([]uint, 0, len(newFeeds))
			for _, f := range newFeeds {
				ids = append(ids, f.ID)
			}
			if err := h.DB.Model(&database.Feed{}).Where("id IN ?", ids).Update("next_fetch_at", nextRun).Error; err != nil {
				utils.Warnf("[OPML] 设置延迟首次抓取时间失败: %v", err)
			}
		}
	}

	data := gin.H{
		"imported":        imported,
		"skipped":         skipped,
		"invalid":         invalid,
		"not_selected":    notSelected,
		"new_folders":     len(folderSet),
		"fetch_started":   fetchStarted,
		"background_sync": 0,
		"fetch_mode":      fetchMode,
	}
	if fetchMode == "background" && fetchStarted {
		data["background_sync"] = len(newFeeds)
	}
	if jobID != "" {
		data["job_id"] = jobID
	}
	if syncSummary != nil {
		data["sync_summary"] = syncSummary
	}

	c.JSON(http.StatusOK, withMessage(gin.H{
		"code":    200,
		"message": fmt.Sprintf("导入完成：新增 %d 个，跳过 %d 个（已存在），新建分组 %d 个", imported, skipped, len(folderSet)),
		"data":    data,
	}, "api.opml.imported", map[string]any{
		"imported":    imported,
		"skipped":     skipped,
		"new_folders": len(folderSet),
	}))
}
