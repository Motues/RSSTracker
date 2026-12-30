package database

import (
	"fmt"
	"sync/atomic"

	"rss-tracker-backend/utils"

	"gorm.io/gorm"
)

const (
	// ftsTable 是 articles 的 FTS5 外部内容虚表名。
	ftsTable = "articles_fts"
	// 优先使用 trigram（对中文子串搜索友好），不可用时回退 unicode61。
	ftsTrigram   = "trigram"
	ftsUnicode61 = "unicode61"
)

// ftsAvailable 记录当前进程是否成功启用了 FTS5。
// 进程级状态，由 atomic 保护；SetupFTS 成功置 true，失败/不可用置 false。
var ftsAvailable atomic.Bool

// FTSAvailable 返回当前连接是否成功启用 FTS5 全文索引。
func FTSAvailable() bool {
	return ftsAvailable.Load()
}

// SetupFTS 初始化 articles 的 FTS5 全文索引与增删改同步触发器。
//
// 它优先创建 tokenize='trigram' 的虚表，trigram 不可用时退回 unicode61；
// 若 FTS5 模块本身不可用，则记录警告并禁用 FTS（调用方应回退到 LIKE 搜索）。
func SetupFTS(db *gorm.DB) error {
	if db == nil {
		ftsAvailable.Store(false)
		return fmt.Errorf("数据库连接为空")
	}
	if !sqliteObjectExists(db, "table", "articles") {
		ftsAvailable.Store(false)
		utils.Warnf("[FTS] articles 表不存在，跳过 FTS5 初始化（全文搜索将回退 LIKE）")
		return fmt.Errorf("articles 表不存在")
	}

	existed := sqliteObjectExists(db, "table", ftsTable)
	if !existed {
		var createErr error
		for _, tokenizer := range []string{ftsTrigram, ftsUnicode61} {
			stmt := fmt.Sprintf(
				"CREATE VIRTUAL TABLE %s USING fts5(title, description, content='articles', content_rowid='id', tokenize='%s')",
				ftsTable, tokenizer,
			)
			if err := db.Exec(stmt).Error; err != nil {
				createErr = err
				utils.Warnf("[FTS] 使用 tokenize=%s 创建 FTS5 虚表失败: %v", tokenizer, err)
				continue
			}
			createErr = nil
			if tokenizer == ftsUnicode61 {
				utils.Warnf("[FTS] trigram 分词器不可用，FTS5 回退到 unicode61")
			}
			break
		}
		if createErr != nil {
			ftsAvailable.Store(false)
			utils.Warnf("[FTS] FTS5 不可用，全文搜索将回退到 LIKE: %v", createErr)
			return createErr
		}
	}

	// 触发器缺失时（例如历史库只建了虚表）也需要重建一次索引。
	triggersMissing := false
	for _, name := range []string{"articles_fts_ai", "articles_fts_ad", "articles_fts_au"} {
		if !sqliteObjectExists(db, "trigger", name) {
			triggersMissing = true
			break
		}
	}

	// 先删后建，保证触发器定义与当前代码一致。
	for _, stmt := range ftsDropTriggerStatements {
		if err := db.Exec(stmt).Error; err != nil {
			ftsAvailable.Store(false)
			return fmt.Errorf("清理 FTS5 同步触发器失败: %w", err)
		}
	}
	for _, stmt := range ftsCreateTriggerStatements {
		if err := db.Exec(stmt).Error; err != nil {
			ftsAvailable.Store(false)
			return fmt.Errorf("创建 FTS5 同步触发器失败: %w", err)
		}
	}

	needsRebuild := !existed || triggersMissing
	if !needsRebuild {
		var articleCount, ftsCount int64
		if err := db.Model(&Article{}).Count(&articleCount).Error; err != nil {
			ftsAvailable.Store(false)
			return fmt.Errorf("统计 articles 行数失败: %w", err)
		}
		ftsCount, err := ftsIndexRowCount(db)
		if err != nil {
			ftsAvailable.Store(false)
			return fmt.Errorf("统计 FTS 索引行数失败: %w", err)
		}
		needsRebuild = articleCount != ftsCount
	}

	if needsRebuild {
		var articleCount int64
		if err := db.Model(&Article{}).Count(&articleCount).Error; err != nil {
			ftsAvailable.Store(false)
			return fmt.Errorf("统计 articles 行数失败: %w", err)
		}
		// 即使 articles 为空也要执行 rebuild：索引里可能残留已删除文章的旧行。
		if err := db.Exec("INSERT INTO articles_fts(articles_fts) VALUES('rebuild')").Error; err != nil {
			ftsAvailable.Store(false)
			return fmt.Errorf("重建 FTS5 索引失败: %w", err)
		}
		utils.Infof("[FTS] 已重建 FTS5 索引（%d 篇文章）", articleCount)
	}

	ftsAvailable.Store(true)
	return nil
}

// ftsIndexRowCount 返回 FTS 索引中实际维护的文档数。
// 外部内容虚表的 SELECT COUNT(*) 会被优化为读取 articles 内容表，无法反映索引是否
// 陈旧（例如触发器缺失或历史直接写入）；因此优先读取 _docsize 影子表中的索引行数。
func ftsIndexRowCount(db *gorm.DB) (int64, error) {
	var count int64
	query := "SELECT COUNT(*) FROM " + ftsTable
	if sqliteObjectExists(db, "table", ftsTable+"_docsize") {
		query = "SELECT COUNT(*) FROM " + ftsTable + "_docsize"
	}
	if err := db.Raw(query).Scan(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

// sqliteObjectExists 判断 sqlite_master 中是否存在指定类型与名称的对象。
// type 用 'table' / 'trigger'；虚拟表同样以 table 形式记录。
func sqliteObjectExists(db *gorm.DB, objType, name string) bool {
	var count int64
	if err := db.Raw("SELECT COUNT(*) FROM sqlite_master WHERE type = ? AND name = ?", objType, name).Scan(&count).Error; err != nil {
		return false
	}
	return count > 0
}

// ftsDropTriggerStatements 删除旧的同步触发器（IF EXISTS 保证幂等）。
var ftsDropTriggerStatements = []string{
	"DROP TRIGGER IF EXISTS articles_fts_ai",
	"DROP TRIGGER IF EXISTS articles_fts_ad",
	"DROP TRIGGER IF EXISTS articles_fts_au",
}

// ftsCreateTriggerStatements 建立 articles → articles_fts 的同步触发器。
// 外部内容 FTS5 表使用特殊命令 'delete' 删除旧索引行，并传入旧列值。
var ftsCreateTriggerStatements = []string{
	`CREATE TRIGGER articles_fts_ai AFTER INSERT ON articles BEGIN
		INSERT INTO articles_fts(rowid, title, description) VALUES (new.id, new.title, new.description);
	END`,
	`CREATE TRIGGER articles_fts_ad AFTER DELETE ON articles BEGIN
		INSERT INTO articles_fts(articles_fts, rowid, title, description) VALUES ('delete', old.id, old.title, old.description);
	END`,
	`CREATE TRIGGER articles_fts_au AFTER UPDATE OF title, description ON articles BEGIN
		INSERT INTO articles_fts(articles_fts, rowid, title, description) VALUES ('delete', old.id, old.title, old.description);
		INSERT INTO articles_fts(rowid, title, description) VALUES (new.id, new.title, new.description);
	END`,
}
