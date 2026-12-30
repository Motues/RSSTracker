package database

import (
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// newFTSMemoryDB 打开一个仅含测试所需表的 SQLite 内存库。
// 内存库只在单个连接内共享，因此把连接池限制为 1。
func newFTSMemoryDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("underlying db: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })

	if err := db.AutoMigrate(&Folder{}, &Feed{}, &Article{}); err != nil {
		t.Fatalf("auto migrate: %v", err)
	}
	return db
}

func createFTSArticle(t *testing.T, db *gorm.DB, feedID uint, guid, title, description string) Article {
	t.Helper()
	article := Article{
		FeedID:      feedID,
		GUID:        guid,
		Title:       title,
		Description: description,
		PubDate:     time.Now().UTC(),
	}
	if err := db.Create(&article).Error; err != nil {
		t.Fatalf("create article: %v", err)
	}
	return article
}

func ftsMatchRowIDs(t *testing.T, db *gorm.DB, match string) []uint {
	t.Helper()
	var ids []uint
	if err := db.Raw("SELECT rowid FROM articles_fts WHERE articles_fts MATCH ? ORDER BY rowid", match).Scan(&ids).Error; err != nil {
		t.Fatalf("fts match %q: %v", match, err)
	}
	return ids
}

func containsUint(values []uint, target uint) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func ftsTableSQL(t *testing.T, db *gorm.DB) string {
	t.Helper()
	var sql string
	if err := db.Raw("SELECT sql FROM sqlite_master WHERE type = 'table' AND name = 'articles_fts'").Scan(&sql).Error; err != nil {
		t.Fatalf("read fts table sql: %v", err)
	}
	return sql
}

func TestSetupFTSRebuildsExistingArticles(t *testing.T) {
	db := newFTSMemoryDB(t)
	feed := Feed{URL: "https://example.com/fts-rebuild", Title: "FTS", HasSynced: true}
	if err := db.Create(&feed).Error; err != nil {
		t.Fatalf("create feed: %v", err)
	}

	// 先有文章，再初始化 FTS，应触发首次 rebuild。
	article := createFTSArticle(t, db, feed.ID, "existing", "人工智能前沿", "golang search engine")
	second := createFTSArticle(t, db, feed.ID, "second", "Machine Learning Notes", "neural networks")

	if err := SetupFTS(db); err != nil {
		t.Fatalf("SetupFTS: %v", err)
	}
	if !FTSAvailable() {
		t.Fatal("FTSAvailable() = false after successful SetupFTS")
	}
	if sql := ftsTableSQL(t, db); !strings.Contains(strings.ToLower(sql), "trigram") {
		t.Fatalf("expected trigram tokenizer, got %q", sql)
	}

	// 中文 3 字以上应按 trigram 命中。
	if ids := ftsMatchRowIDs(t, db, `"人工智能"`); !containsUint(ids, article.ID) {
		t.Fatalf("Chinese >=3 runes not indexed: %v", ids)
	}
	// 标题与描述都进入索引。
	if ids := ftsMatchRowIDs(t, db, `"golang"`); !containsUint(ids, article.ID) {
		t.Fatalf("description not indexed: %v", ids)
	}
	if ids := ftsMatchRowIDs(t, db, `"Learning"`); !containsUint(ids, second.ID) {
		t.Fatalf("title not indexed: %v", ids)
	}
	// 引号短语查询。
	if ids := ftsMatchRowIDs(t, db, `"search engine"`); !containsUint(ids, article.ID) {
		t.Fatalf("quoted phrase not indexed: %v", ids)
	}
}

func TestSetupFTSSyncsInsertUpdateDelete(t *testing.T) {
	db := newFTSMemoryDB(t)
	if err := SetupFTS(db); err != nil {
		t.Fatalf("SetupFTS: %v", err)
	}
	feed := Feed{URL: "https://example.com/fts-sync", Title: "FTS", HasSynced: true}
	if err := db.Create(&feed).Error; err != nil {
		t.Fatalf("create feed: %v", err)
	}

	// INSERT 触发器。
	article := createFTSArticle(t, db, feed.ID, "sync", "kafka streams", "event driven pipeline")
	if ids := ftsMatchRowIDs(t, db, `"kafka"`); !containsUint(ids, article.ID) {
		t.Fatalf("insert trigger did not index title: %v", ids)
	}

	// UPDATE OF title：旧词应被删除，新词应可查，未变列仍可查。
	if err := db.Model(&article).Update("title", "rabbitmq queues").Error; err != nil {
		t.Fatalf("update title: %v", err)
	}
	if ids := ftsMatchRowIDs(t, db, `"kafka"`); containsUint(ids, article.ID) {
		t.Fatalf("update trigger did not remove old title: %v", ids)
	}
	if ids := ftsMatchRowIDs(t, db, `"rabbitmq"`); !containsUint(ids, article.ID) {
		t.Fatalf("update trigger did not index new title: %v", ids)
	}
	if ids := ftsMatchRowIDs(t, db, `"pipeline"`); !containsUint(ids, article.ID) {
		t.Fatalf("update trigger lost description index: %v", ids)
	}

	// UPDATE OF description。
	if err := db.Model(&article).Update("description", "message broker").Error; err != nil {
		t.Fatalf("update description: %v", err)
	}
	if ids := ftsMatchRowIDs(t, db, `"pipeline"`); containsUint(ids, article.ID) {
		t.Fatalf("update trigger did not remove old description: %v", ids)
	}
	if ids := ftsMatchRowIDs(t, db, `"broker"`); !containsUint(ids, article.ID) {
		t.Fatalf("update trigger did not index new description: %v", ids)
	}

	// 同时修改 title 与 description。
	if err := db.Model(&article).Updates(map[string]any{"title": "plain text", "description": "nothing special"}).Error; err != nil {
		t.Fatalf("update both: %v", err)
	}
	if ids := ftsMatchRowIDs(t, db, `"rabbitmq"`); containsUint(ids, article.ID) {
		t.Fatalf("old title still indexed after multi-column update: %v", ids)
	}
	if ids := ftsMatchRowIDs(t, db, `"special"`); !containsUint(ids, article.ID) {
		t.Fatalf("new description not indexed after multi-column update: %v", ids)
	}

	// 更新非索引列不影响全文索引。
	if err := db.Model(&article).Update("is_read", true).Error; err != nil {
		t.Fatalf("update is_read: %v", err)
	}
	if ids := ftsMatchRowIDs(t, db, `"plain"`); !containsUint(ids, article.ID) {
		t.Fatalf("unrelated update broke index: %v", ids)
	}

	// DELETE 触发器：使用特殊命令 'delete' 清理旧索引行。
	if err := db.Delete(&article).Error; err != nil {
		t.Fatalf("delete article: %v", err)
	}
	for _, match := range []string{`"plain"`, `"text"`, `"special"`} {
		if ids := ftsMatchRowIDs(t, db, match); len(ids) != 0 {
			t.Fatalf("delete trigger left index rows for %s: %v", match, ids)
		}
	}
	var count int64
	if err := db.Raw("SELECT COUNT(*) FROM articles_fts").Scan(&count).Error; err != nil {
		t.Fatalf("count fts: %v", err)
	}
	if count != 0 {
		t.Fatalf("FTS row count after delete = %d, want 0", count)
	}
}

func TestSetupFTSIdempotentAndRebuildsStaleIndex(t *testing.T) {
	db := newFTSMemoryDB(t)
	feed := Feed{URL: "https://example.com/fts-idempotent", Title: "FTS", HasSynced: true}
	if err := db.Create(&feed).Error; err != nil {
		t.Fatalf("create feed: %v", err)
	}
	article := createFTSArticle(t, db, feed.ID, "stale", "stale index entry", "should be recoverable")

	if err := SetupFTS(db); err != nil {
		t.Fatalf("SetupFTS first: %v", err)
	}
	// 重复调用应幂等：触发器不重复创建，数据仍可查询。
	if err := SetupFTS(db); err != nil {
		t.Fatalf("SetupFTS second: %v", err)
	}
	if ids := ftsMatchRowIDs(t, db, `"stale"`); !containsUint(ids, article.ID) {
		t.Fatalf("index missing after second setup: %v", ids)
	}

	var triggerCount int64
	if err := db.Raw("SELECT COUNT(*) FROM sqlite_master WHERE type = 'trigger' AND tbl_name = 'articles'").Scan(&triggerCount).Error; err != nil {
		t.Fatalf("count triggers: %v", err)
	}
	if triggerCount != 3 {
		t.Fatalf("trigger count = %d, want 3", triggerCount)
	}

	// 人为从 FTS 索引中删除一行（不删除 articles），制造行数不一致。
	if err := db.Exec("INSERT INTO articles_fts(articles_fts, rowid, title, description) VALUES ('delete', ?, ?, ?)", article.ID, article.Title, article.Description).Error; err != nil {
		t.Fatalf("simulate stale index: %v", err)
	}
	if ids := ftsMatchRowIDs(t, db, `"stale"`); len(ids) != 0 {
		t.Fatalf("expected simulated stale index to miss article, got %v", ids)
	}

	// 再次初始化应根据行数差异 rebuild 恢复索引。
	if err := SetupFTS(db); err != nil {
		t.Fatalf("SetupFTS after stale: %v", err)
	}
	if ids := ftsMatchRowIDs(t, db, `"stale"`); !containsUint(ids, article.ID) {
		t.Fatalf("SetupFTS did not rebuild stale index: %v", ids)
	}
}

func TestSetupFTSRebuildsWhenIndexHasExtraRows(t *testing.T) {
	db := newFTSMemoryDB(t)
	if err := SetupFTS(db); err != nil {
		t.Fatalf("SetupFTS: %v", err)
	}
	feed := Feed{URL: "https://example.com/fts-extra", Title: "FTS", HasSynced: true}
	if err := db.Create(&feed).Error; err != nil {
		t.Fatalf("create feed: %v", err)
	}
	article := createFTSArticle(t, db, feed.ID, "extra", "orphan candidate", "should disappear")

	// 删掉 delete 触发器后再删文章，模拟索引残留（articles 为空但 FTS 还有行）。
	if err := db.Exec("DROP TRIGGER articles_fts_ad").Error; err != nil {
		t.Fatalf("drop delete trigger: %v", err)
	}
	if err := db.Delete(&article).Error; err != nil {
		t.Fatalf("delete article: %v", err)
	}
	if ids := ftsMatchRowIDs(t, db, `"orphan"`); len(ids) == 0 {
		t.Fatalf("expected stale row in index before repair")
	}
	var articleCount int64
	db.Model(&Article{}).Count(&articleCount)
	if articleCount != 0 {
		t.Fatalf("article count = %d, want 0", articleCount)
	}

	// 再次初始化应重建并清掉多余索引行。
	if err := SetupFTS(db); err != nil {
		t.Fatalf("SetupFTS repair: %v", err)
	}
	if ids := ftsMatchRowIDs(t, db, `"orphan"`); len(ids) != 0 {
		t.Fatalf("stale index row survived rebuild: %v", ids)
	}
}

func TestSetupFTSDisabledWhenArticlesTableMissing(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("underlying db: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })

	if err := SetupFTS(db); err == nil {
		t.Fatal("SetupFTS without articles table should fail")
	}
	if FTSAvailable() {
		t.Fatal("FTSAvailable() = true after failed SetupFTS")
	}
}
