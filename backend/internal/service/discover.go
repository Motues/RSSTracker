package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"rss-tracker-backend/internal/apperr"
	"rss-tracker-backend/internal/database"
	"rss-tracker-backend/utils"
	"strings"
	"time"

	"gorm.io/gorm"
)

// 扫描专用的 HTTP 客户端，短超时避免阻塞过久
var scanClient = &http.Client{
	CheckRedirect: guardRedirects,
	Timeout:       12 * time.Second,
	Transport: &http.Transport{
		MaxIdleConns:        10,
		MaxIdleConnsPerHost: 2,
		IdleConnTimeout:     15 * time.Second,
		DialContext:         guardedDialContext,
		TLSHandshakeTimeout: 10 * time.Second,
	},
}

// 探测阶段单次响应最多读取 4MB
const maxProbeBytes = 4 << 20

// 常见的 RSS/Atom 路径，按常见度排序
var commonFeedPaths = []string{
	"/feed.xml",
	"/feed",
	"/rss.xml",
	"/rss",
	"/atom.xml",
	"/index.xml",
	"/feeds/posts/default",
	"/?feed=rss2",
}

var (
	linkTagRe  = regexp.MustCompile(`(?is)<link\s[^>]*>`)
	anchorRe   = regexp.MustCompile(`(?is)<a\s[^>]*href\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	attrRe     = regexp.MustCompile(`(?is)([a-zA-Z_:][-a-zA-Z0-9_:.]*)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
	feedBodyRe = regexp.MustCompile(`(?is)<(rss|feed|rdf:RDF)[\s>]`)
)

// ErrNoFeedFound 未找到可用订阅链接
var ErrNoFeedFound = apperr.New("api.errors.noFeedFound", "未找到有效的 RSS 订阅链接", nil)

// NormalizeFeedURL 补全协议并做基本校验
func NormalizeFeedURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", apperr.New("api.errors.feedUrlRequired", "请输入订阅链接", nil)
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return "", apperr.New("api.errors.invalidUrlFormat", "链接格式不正确", nil)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", apperr.New("api.errors.unsupportedScheme", "仅支持 http/https 链接", nil)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := validateOutboundURL(ctx, parsed.String()); err != nil {
		return "", err
	}
	return parsed.String(), nil
}

// looksLikeFeed 粗判响应体是否真的是 RSS/Atom/RDF 文档
func looksLikeFeed(body []byte) bool {
	head := body
	if len(head) > 4096 {
		head = head[:4096]
	}
	if feedBodyRe.Match(head) {
		return true
	}
	return looksLikeJSONFeed(body)
}

// looksLikeJSONFeed 判断响应体是否是 JSON Feed（version 字段 + items 数组）。
func looksLikeJSONFeed(body []byte) bool {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return false
	}
	var doc struct {
		Version string          `json:"version"`
		Items   json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(trimmed, &doc); err != nil {
		return false
	}
	if !strings.HasPrefix(strings.TrimSpace(doc.Version), "https://jsonfeed.org/version/") {
		return false
	}
	items := bytes.TrimSpace(doc.Items)
	return len(items) > 0 && items[0] == '['
}

// ProbeFeed 判断某个 URL 是否可直接作为订阅源使用
func ProbeFeed(ctx context.Context, rawURL string) bool {
	req, err := http.NewRequestWithContext(ctx, "GET", rawURL, nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/feed+json, application/xml, text/xml, */*")

	resp, err := scanClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return false
	}

	body, err := readLimited(resp.Body, maxProbeBytes, "探测响应")
	if err != nil {
		return false
	}
	if !looksLikeFeed(body) {
		return false
	}

	if _, _, err := parseFeedXML(body); err != nil {
		return false
	}
	return true
}

// DiscoverFeedURL 从任意 URL（可以是网站首页）探测可用的订阅链接。
// 返回最终使用的链接与是否发生了“自动发现”。若用户给的本身就是订阅源，则原样返回。
func DiscoverFeedURL(raw string) (string, bool, error) {
	target, err := NormalizeFeedURL(raw)
	if err != nil {
		return "", false, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// 1. 本身就是订阅源
	if ProbeFeed(ctx, target) {
		return target, false, nil
	}

	// 2. 收集候选链接并逐个验证
	candidates, err := feedCandidates(ctx, target)
	if err != nil {
		return "", false, err
	}
	for _, candidate := range candidates {
		if candidate == target {
			continue
		}
		if ProbeFeed(ctx, candidate) {
			utils.Infof("[Discover] %s → %s", target, candidate)
			return candidate, true, nil
		}
	}

	return "", false, ErrNoFeedFound
}

// feedCandidates 收集可能的订阅链接：页面声明的 feed、常见路径、页面内的 rss 链接
func feedCandidates(ctx context.Context, target string) ([]string, error) {
	parsed, err := url.Parse(target)
	if err != nil {
		return nil, apperr.New("api.errors.invalidUrlFormat", "链接格式不正确", nil)
	}

	req, err := http.NewRequestWithContext(ctx, "GET", target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

	resp, err := scanClient.Do(req)
	if err != nil {
		if errors.Is(err, ErrPrivateNetworkBlocked) {
			return nil, ErrPrivateNetworkBlocked
		}
		return nil, apperr.Wrap("api.errors.unreachableAddressDetail", "无法访问该地址: "+err.Error(), map[string]any{"detail": err.Error()}, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return nil, apperr.New("api.errors.httpStatus", fmt.Sprintf("该地址返回 HTTP %d", resp.StatusCode), map[string]any{"status": resp.StatusCode})
	}

	body, err := readLimited(resp.Body, maxProbeBytes, "页面响应")
	if err != nil {
		return nil, apperr.Wrap("api.errors.readPageFailed", "读取页面内容失败: "+err.Error(), map[string]any{"detail": err.Error()}, err)
	}

	var candidates []string
	seen := map[string]bool{}
	base := parsed.Scheme + "://" + parsed.Host
	add := func(rawHref string) {
		rawHref = strings.TrimSpace(rawHref)
		if rawHref == "" || strings.HasPrefix(rawHref, "data:") || strings.HasPrefix(rawHref, "javascript:") {
			return
		}
		ref, err := url.Parse(rawHref)
		if err != nil {
			return
		}
		resolved := parsed.ResolveReference(ref)
		resolved.Fragment = ""
		final := resolved.String()
		if seen[final] {
			return
		}
		seen[final] = true
		candidates = append(candidates, final)
	}

	// 2.1 HTML 中声明的 feed
	for _, tag := range linkTagRe.FindAllString(string(body), -1) {
		attrs := parseAttrs(tag)
		rel := strings.ToLower(attrs["rel"])
		typ := strings.ToLower(attrs["type"])
		if attrs["href"] == "" || !strings.Contains(rel, "alternate") {
			continue
		}
		if strings.Contains(typ, "rss") || strings.Contains(typ, "atom") || strings.Contains(typ, "feed+json") {
			add(attrs["href"])
		}
	}

	// 2.2 同源常见路径：优先当前目录（/blog → /blog/feed.xml），再回退到站点根目录
	for _, dir := range candidateDirs(parsed.Path) {
		for _, p := range dirFeedFiles {
			add(joinURLPath(parsed.Scheme, parsed.Host, dir, p))
		}
	}
	for _, p := range commonFeedPaths {
		add(base + p)
	}

	// 2.3 页面内形如 rss/feed/atom 的链接
	for _, m := range anchorRe.FindAllStringSubmatch(string(body), -1) {
		href := m[1]
		if href == "" {
			href = m[2]
		}
		lower := strings.ToLower(href)
		if strings.Contains(lower, "rss") || strings.Contains(lower, "atom") || strings.Contains(lower, "feed") {
			add(href)
		}
	}

	return candidates, nil
}

// dirFeedFiles 在某个目录下尝试的常见订阅文件名
var dirFeedFiles = []string{"/feed.xml", "/feed", "/rss.xml", "/rss", "/atom.xml", "/index.xml"}

// candidateDirs 计算要尝试的目录：栏目页先试自身，文件类路径试其父目录
func candidateDirs(p string) []string {
	var dirs []string
	seen := map[string]bool{}
	push := func(d string) {
		d = strings.TrimSuffix(d, "/")
		if d == "/" {
			d = ""
		}
		if seen[d] {
			return
		}
		seen[d] = true
		dirs = append(dirs, d)
	}

	if p == "" || p == "/" {
		push("")
		return dirs
	}

	// 末段不含点号时视为栏目页（/blog），优先尝试同目录下的 feed 文件
	if last := path.Base(p); !strings.Contains(last, ".") {
		push(p)
	}
	push(path.Dir(p))
	return dirs
}

// joinURLPath 拼出 scheme://host + dir + file
func joinURLPath(scheme, host, dir, file string) string {
	return scheme + "://" + host + dir + file
}

// parseAttrs 解析标签内的属性键值对
func parseAttrs(tag string) map[string]string {
	attrs := map[string]string{}
	for _, m := range attrRe.FindAllStringSubmatch(tag, -1) {
		key := strings.ToLower(m[1])
		value := m[2]
		if value == "" {
			value = m[3]
		}
		if value == "" {
			value = m[4]
		}
		if _, exists := attrs[key]; !exists {
			attrs[key] = value
		}
	}
	return attrs
}

// ScanFeedAlternatives 在 feed 失效时自动探测替代链接，找到后写入 suggested_url
func ScanFeedAlternatives(db *gorm.DB, feedID uint, originalURL string) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if _, err := RescanFeedAlternatives(ctx, db, feedID, originalURL); err != nil {
		utils.Warnf("[Scan] feed#%d 扫描替代链接失败: %v", feedID, err)
	}
}

// RescanFeedAlternatives 同步探测替代链接并写入 suggested_url，返回找到的链接（未找到时为空）。
func RescanFeedAlternatives(ctx context.Context, db *gorm.DB, feedID uint, originalURL string) (string, error) {
	utils.Infof("[Scan] 开始为 feed#%d 扫描替代链接: %s", feedID, originalURL)

	target, err := NormalizeFeedURL(originalURL)
	if err != nil {
		utils.Warnf("[Scan] URL 解析失败: %v", err)
		return "", nil
	}

	candidates, err := feedCandidates(ctx, target)
	if err != nil {
		utils.Warnf("[Scan] feed#%d 收集候选链接失败: %v", feedID, err)
		return "", nil
	}

	for _, candidate := range candidates {
		if candidate == target {
			continue
		}
		// 已被其他订阅使用则跳过，避免建议重复链接
		var count int64
		db.Model(&database.Feed{}).Where("url = ? AND id != ?", candidate, feedID).Count(&count)
		if count > 0 {
			continue
		}
		if ProbeFeed(ctx, candidate) {
			utils.Infof("[Scan] feed#%d 找到替代链接: %s", feedID, candidate)
			if err := db.Model(&database.Feed{}).Where("id = ?", feedID).Update("suggested_url", candidate).Error; err != nil {
				utils.Errorf("[Scan] feed#%d 保存替代链接失败: %v", feedID, err)
				return "", err
			}
			return candidate, nil
		}
	}

	utils.Infof("[Scan] feed#%d 未找到替代链接", feedID)
	return "", nil
}
