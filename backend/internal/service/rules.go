package service

import (
	"fmt"
	"strings"

	"rss-tracker-backend/internal/database"

	"github.com/mmcdole/gofeed"
	"gorm.io/gorm"
)

// RuleHighlightColors 允许的高亮颜色（与前端色板对应）
var RuleHighlightColors = []string{"amber", "red", "green", "blue", "purple"}

// IsValidHighlightColor 判断高亮颜色是否合法（空字符串视为默认 amber）
func IsValidHighlightColor(color string) bool {
	color = strings.TrimSpace(color)
	if color == "" {
		return true
	}
	for _, item := range RuleHighlightColors {
		if item == color {
			return true
		}
	}
	return false
}

// RuleMatchResult 一条文章命中规则后需要执行的动作集合
type RuleMatchResult struct {
	MarkRead        bool
	Star            bool
	Ignore          bool
	HighlightLabel  string
	HighlightColor  string
	IgnoredRuleID   *uint
	HighlightRuleID *uint
}

// RuleMatchContainsKeyword 判断关键词是否命中标题或摘要（不区分大小写）
func ruleMatches(r database.Rule, feedID uint, title, description, author string) bool {
	if !r.Enabled {
		return false
	}
	if r.FeedID != nil && *r.FeedID != feedID {
		return false
	}
	hasCondition := false
	if kw := strings.TrimSpace(r.Keyword); kw != "" {
		hasCondition = true
		needle := strings.ToLower(kw)
		haystack := strings.ToLower(title + "\n" + description)
		if !strings.Contains(haystack, needle) {
			return false
		}
	}
	if au := strings.TrimSpace(r.Author); au != "" {
		hasCondition = true
		if !strings.Contains(strings.ToLower(author), strings.ToLower(au)) {
			return false
		}
	}
	// 没有任何匹配条件的规则不生效，避免误伤全部文章
	return hasCondition
}

// MatchRules 按顺序应用所有启用的规则；同一篇文章命中多条规则时动作累加，
// 忽略与高亮以最后命中的规则为准。
func MatchRules(rules []database.Rule, feedID uint, title, description, author string) RuleMatchResult {
	var out RuleMatchResult
	for _, rule := range rules {
		if !ruleMatches(rule, feedID, title, description, author) {
			continue
		}
		if rule.MarkRead {
			out.MarkRead = true
		}
		if rule.Star {
			out.Star = true
		}
		if rule.Ignore {
			out.Ignore = true
			id := rule.ID
			out.IgnoredRuleID = &id
		}
		if label := strings.TrimSpace(rule.HighlightLabel); label != "" {
			out.HighlightLabel = label
			color := strings.TrimSpace(rule.HighlightColor)
			if color == "" {
				color = "amber"
			}
			out.HighlightColor = color
			id := rule.ID
			out.HighlightRuleID = &id
		}
	}
	return out
}

// articleAuthor 从 gofeed 条目提取作者字符串
func articleAuthor(item *gofeed.Item) string {
	names := make([]string, 0, len(item.Authors)+1)
	for _, p := range item.Authors {
		if p != nil && strings.TrimSpace(p.Name) != "" {
			names = append(names, strings.TrimSpace(p.Name))
		}
	}
	if len(names) == 0 && item.Author != nil && strings.TrimSpace(item.Author.Name) != "" {
		names = append(names, strings.TrimSpace(item.Author.Name))
	}
	return strings.Join(names, ", ")
}

// loadEnabledRules 读取当前启用的规则（按排序与 ID 顺序）
func loadEnabledRules(db *gorm.DB) ([]database.Rule, error) {
	var rules []database.Rule
	err := db.Where("enabled = ?", true).Order("sort_order asc").Order("id asc").Find(&rules).Error
	return rules, err
}

// ApplyRuleToExistingArticles 将某条规则应用到已有文章，返回受影响文章数。
func ApplyRuleToExistingArticles(db *gorm.DB, rule database.Rule) (int64, error) {
	if !rule.Enabled {
		return 0, nil
	}
	hasAction := rule.MarkRead || rule.Star || rule.Ignore || strings.TrimSpace(rule.HighlightLabel) != ""
	if !hasAction {
		return 0, nil
	}
	hasCondition := strings.TrimSpace(rule.Keyword) != "" || strings.TrimSpace(rule.Author) != ""
	if !hasCondition {
		return 0, nil
	}

	baseQuery := func(tx *gorm.DB) *gorm.DB {
		q := tx.Model(&database.Article{})
		if rule.FeedID != nil {
			q = q.Where("feed_id = ?", *rule.FeedID)
		}
		if kw := strings.TrimSpace(rule.Keyword); kw != "" {
			like := "%" + escapeRuleLike(kw) + "%"
			q = q.Where("(title LIKE ? ESCAPE '\\' OR description LIKE ? ESCAPE '\\')", like, like)
		}
		if au := strings.TrimSpace(rule.Author); au != "" {
			like := "%" + escapeRuleLike(au) + "%"
			q = q.Where("author LIKE ? ESCAPE '\\'", like)
		}
		return q
	}

	var affected int64
	const batchSize = 300
	var lastID uint
	for {
		var batch []database.Article
		if err := baseQuery(db).Where("id > ?", lastID).Order("id asc").Limit(batchSize).Find(&batch).Error; err != nil {
			return affected, fmt.Errorf("查询匹配文章失败: %w", err)
		}
		if len(batch) == 0 {
			break
		}
		lastID = batch[len(batch)-1].ID

		err := db.Transaction(func(tx *gorm.DB) error {
			for _, article := range batch {
				updates := map[string]interface{}{}
				if rule.MarkRead && !article.IsRead {
					updates["is_read"] = true
				}
				if rule.Star && !article.IsStarred {
					updates["is_starred"] = true
				}
				if rule.Ignore && (!article.IsIgnored || article.IgnoredRuleID == nil || *article.IgnoredRuleID != rule.ID) {
					updates["is_ignored"] = true
					updates["ignored_rule_id"] = rule.ID
				}
				if label := strings.TrimSpace(rule.HighlightLabel); label != "" {
					color := strings.TrimSpace(rule.HighlightColor)
					if color == "" {
						color = "amber"
					}
					if article.HighlightLabel != label || article.HighlightColor != color || article.HighlightRuleID == nil || *article.HighlightRuleID != rule.ID {
						updates["highlight_label"] = label
						updates["highlight_color"] = color
						updates["highlight_rule_id"] = rule.ID
					}
				}
				if len(updates) == 0 {
					continue
				}
				if err := tx.Model(&database.Article{}).Where("id = ?", article.ID).Updates(updates).Error; err != nil {
					return err
				}
				affected++
			}
			return nil
		})
		if err != nil {
			return affected, err
		}
		if len(batch) < batchSize {
			break
		}
	}
	if affected > 0 {
		if err := RecalibrateUnreadCounts(db); err != nil {
			return affected, err
		}
	}
	return affected, nil
}

// DeleteRuleAndClearEffects 删除规则，并撤销该规则在已有文章上的忽略/高亮效果。
func DeleteRuleAndClearEffects(db *gorm.DB, ruleID uint) error {
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&database.Article{}).Where("ignored_rule_id = ?", ruleID).
			Updates(map[string]interface{}{"is_ignored": false, "ignored_rule_id": nil}).Error; err != nil {
			return err
		}
		if err := tx.Model(&database.Article{}).Where("highlight_rule_id = ?", ruleID).
			Updates(map[string]interface{}{"highlight_label": "", "highlight_color": "", "highlight_rule_id": nil}).Error; err != nil {
			return err
		}
		return tx.Delete(&database.Rule{}, ruleID).Error
	})
	if err != nil {
		return err
	}
	return RecalibrateUnreadCounts(db)
}

func escapeRuleLike(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "%", "\\%")
	s = strings.ReplaceAll(s, "_", "\\_")
	return s
}
