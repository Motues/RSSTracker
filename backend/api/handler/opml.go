package handler

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"rss-tracker-backend/internal/database"
	"rss-tracker-backend/internal/service"
	"rss-tracker-backend/utils"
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
	URL    string
	Folder string
}

func collectOpmlFeeds(outlines []opmlOutline, path []string) []opmlFeedEntry {
	var entries []opmlFeedEntry
	for _, o := range outlines {
		url := strings.TrimSpace(o.XMLURL)
		if url != "" {
			entries = append(entries, opmlFeedEntry{URL: url, Folder: strings.Join(path, " / ")})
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

func (h *Handler) ImportFeeds(c *gin.Context) {
	// 限制请求体大小，避免超大文件直接读入/落盘
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxOPMLBytes+64<<10)
	file, err := c.FormFile("file")
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) || strings.Contains(err.Error(), "request body too large") {
			fail(c, http.StatusBadRequest, "OPML 文件过大", "api.errors.fileTooLarge", map[string]any{"max_mb": maxOPMLBytes >> 20})
			return
		}
		fail(c, http.StatusBadRequest, "请上传 OPML 文件", "api.errors.uploadOpmlRequired", nil)
		return
	}
	if file.Size > maxOPMLBytes {
		fail(c, http.StatusBadRequest, "OPML 文件过大", "api.errors.fileTooLarge", map[string]any{"max_mb": maxOPMLBytes >> 20})
		return
	}

	f, err := file.Open()
	if err != nil {
		fail(c, http.StatusBadRequest, "无法读取文件", "api.errors.readFileFailed", nil)
		return
	}
	defer f.Close()

	var doc opmlDoc
	if err := xml.NewDecoder(f).Decode(&doc); err != nil {
		fail(c, http.StatusBadRequest, "OPML 格式解析失败", "api.errors.opmlParseFailed", nil)
		return
	}

	entries := collectOpmlFeeds(doc.Body.Outlines, nil)
	if len(entries) == 0 {
		fail(c, http.StatusBadRequest, "未找到 RSS 订阅链接", "api.errors.noFeedLinksFound", nil)
		return
	}

	folderIDByName := map[string]uint{}
	var (
		imported  int
		skipped   int
		invalid   int
		newFeeds  []database.Feed
		folderSet = map[string]bool{}
	)

	err = h.DB.Transaction(func(tx *gorm.DB) error {
		for _, entry := range entries {
			normalizedURL, normalizeErr := service.NormalizeFeedURL(entry.URL)
			if normalizeErr != nil {
				invalid++
				skipped++
				utils.Warnf("[OPML] 跳过非法订阅链接 %q: %v", entry.URL, normalizeErr)
				continue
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

	// 后台并发抓取新导入的订阅，避免同步阻塞
	if len(newFeeds) > 0 {
		go func(feeds []database.Feed) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
			defer cancel()
			service.FetchAll(ctx, h.DB, feeds, h.fetchOptions())
		}(newFeeds)
	}

	c.JSON(http.StatusOK, withMessage(gin.H{
		"code":    200,
		"message": fmt.Sprintf("导入完成：新增 %d 个，跳过 %d 个（已存在），新建分组 %d 个", imported, skipped, len(folderSet)),
		"data": gin.H{
			"imported":        imported,
			"skipped":         skipped,
			"invalid":         invalid,
			"new_folders":     len(folderSet),
			"fetch_started":   len(newFeeds) > 0,
			"background_sync": len(newFeeds),
		},
	}, "api.opml.imported", map[string]any{
		"imported":    imported,
		"skipped":     skipped,
		"new_folders": len(folderSet),
	}))
}
