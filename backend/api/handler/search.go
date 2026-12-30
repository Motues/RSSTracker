package handler

import (
	"rss-tracker-backend/internal/apperr"
	"rss-tracker-backend/internal/database"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gorm.io/gorm"
)

// ftsMinTermRunes 使用 FTS5 trigram 索引时每个词最少需要的字符数。
// trigram 以 3 个字符为单位建索引，更短的词必须回退到 LIKE。
const ftsMinTermRunes = 3

// articleSearch 是搜索语法解析后的结果。
// 同一类条件可能多次出现，统一按 AND 组合。
type articleSearch struct {
	read    []bool
	starred []bool
	feeds   []string
	folders []string
	after   []time.Time
	before  []time.Time
	terms   []string
}

// searchToken 是词法扫描得到的一个搜索词。
type searchToken struct {
	text         string
	startsQuoted bool
}

// parseArticleSearch 解析搜索语法。
//
// 支持引号短语、空白分隔的自由文本，以及不区分大小写的操作符：
// is:unread/read/starred/unstarred、feed:<id|文本>、folder:<id|none|文本>、
// after:YYYY-MM-DD、before:YYYY-MM-DD。未知前缀与普通词按自由文本处理。
func parseArticleSearch(raw string) (articleSearch, error) {
	var search articleSearch

	for _, token := range tokenizeArticleSearch(raw) {
		text := token.text
		if strings.TrimSpace(text) == "" {
			continue
		}

		if !token.startsQuoted {
			if prefix, value, hasColon := strings.Cut(text, ":"); hasColon {
				switch strings.ToLower(prefix) {
				case "is":
					switch strings.ToLower(strings.TrimSpace(value)) {
					case "unread":
						search.read = append(search.read, false)
					case "read":
						search.read = append(search.read, true)
					case "starred":
						search.starred = append(search.starred, true)
					case "unstarred":
						search.starred = append(search.starred, false)
					default:
						search.terms = append(search.terms, text)
					}
					continue
				case "feed":
					if strings.TrimSpace(value) != "" {
						search.feeds = append(search.feeds, value)
					} else {
						search.terms = append(search.terms, text)
					}
					continue
				case "folder":
					if strings.TrimSpace(value) != "" {
						search.folders = append(search.folders, value)
					} else {
						search.terms = append(search.terms, text)
					}
					continue
				case "after", "before":
					date, err := parseSearchDate(value)
					if err != nil {
						return articleSearch{}, apperr.New("api.errors.invalidSearchQuery", "搜索语法不正确", map[string]any{"detail": text})
					}
					if strings.EqualFold(prefix, "after") {
						search.after = append(search.after, date)
					} else {
						search.before = append(search.before, date)
					}
					continue
				}
			}
		}

		search.terms = append(search.terms, text)
	}

	return search, nil
}

// tokenizeArticleSearch 按空白切分搜索串，双引号内的空白不切分。
// 引号内支持转义双引号与反斜杠；引号外的反斜杠按普通字符处理。
func tokenizeArticleSearch(raw string) []searchToken {
	runes := []rune(raw)
	tokens := make([]searchToken, 0, 4)

	var b strings.Builder
	inQuotes := false
	startsQuoted := false
	started := false

	flush := func() {
		if started {
			tokens = append(tokens, searchToken{text: b.String(), startsQuoted: startsQuoted})
		}
		b.Reset()
		inQuotes = false
		startsQuoted = false
		started = false
	}

	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if inQuotes && r == '\\' && i+1 < len(runes) {
			if next := runes[i+1]; next == '"' || next == '\\' {
				b.WriteRune(next)
				started = true
				i++
				continue
			}
		}
		if r == '"' {
			if !started {
				startsQuoted = true
			}
			inQuotes = !inQuotes
			started = true
			continue
		}
		if unicode.IsSpace(r) && !inQuotes {
			flush()
			continue
		}
		b.WriteRune(r)
		started = true
	}
	flush()

	return tokens
}

// parseSearchDate 解析 YYYY-MM-DD，返回该日期 00:00:00 UTC。
func parseSearchDate(value string) (time.Time, error) {
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return time.Time{}, err
	}
	return time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, time.UTC), nil
}

// searchNumericID 判断词是否为数字 ID。
func searchNumericID(value string) (uint, bool) {
	parsed, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64)
	if err != nil {
		return 0, false
	}
	return uint(parsed), true
}

// apply 在已有查询上追加搜索条件（全部 AND 组合）。
func (s articleSearch) apply(db *gorm.DB) *gorm.DB {
	if db == nil {
		return db
	}

	for _, read := range s.read {
		db = db.Where("is_read = ?", read)
	}
	for _, starred := range s.starred {
		db = db.Where("is_starred = ?", starred)
	}

	for _, feed := range s.feeds {
		if id, ok := searchNumericID(feed); ok {
			db = db.Where("feed_id = ?", id)
			continue
		}
		like := "%" + escapeLike(feed) + "%"
		db = db.Where(`feed_id IN (SELECT id FROM feeds WHERE custom_title LIKE ? ESCAPE '\' OR title LIKE ? ESCAPE '\' OR url LIKE ? ESCAPE '\')`, like, like, like)
	}

	for _, folder := range s.folders {
		if strings.EqualFold(folder, "none") {
			db = db.Where("feed_id IN (SELECT id FROM feeds WHERE folder_id IS NULL)")
			continue
		}
		if id, ok := searchNumericID(folder); ok {
			db = db.Where("feed_id IN (SELECT id FROM feeds WHERE folder_id = ?)", id)
			continue
		}
		like := "%" + escapeLike(folder) + "%"
		db = db.Where(`feed_id IN (SELECT id FROM feeds WHERE folder_id IN (SELECT id FROM folders WHERE name LIKE ? ESCAPE '\'))`, like)
	}

	for _, after := range s.after {
		db = db.Where("pub_date >= ?", after)
	}
	for _, before := range s.before {
		db = db.Where("pub_date < ?", before)
	}

	if len(s.terms) == 0 {
		return db
	}

	if s.usesFTS() {
		db = db.Where("articles.id IN (SELECT rowid FROM articles_fts WHERE articles_fts MATCH ?)", buildFTSMatchQuery(s.terms))
		return db
	}

	for _, term := range s.terms {
		like := "%" + escapeLike(term) + "%"
		db = db.Where(`(title LIKE ? ESCAPE '\' OR description LIKE ? ESCAPE '\')`, like, like)
	}
	return db
}

// usesFTS 判断自由文本能否安全地交给 FTS5 trigram 索引处理。
func (s articleSearch) usesFTS() bool {
	if len(s.terms) == 0 || !database.FTSAvailable() {
		return false
	}
	for _, term := range s.terms {
		if utf8.RuneCountInString(term) < ftsMinTermRunes {
			return false
		}
	}
	return true
}

// buildFTSMatchQuery 把每个词用双引号包裹（内部双引号转义为两个双引号）并用 AND 连接。
func buildFTSMatchQuery(terms []string) string {
	parts := make([]string, 0, len(terms))
	for _, term := range terms {
		parts = append(parts, `"`+strings.ReplaceAll(term, `"`, `""`)+`"`)
	}
	return strings.Join(parts, " AND ")
}
