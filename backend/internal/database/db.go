package database

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"rss-tracker-backend/config"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var DB *gorm.DB

func InitDB(cfg *config.Config) {
	// 确保数据库目录存在
	dir := filepath.Dir(cfg.DBPath)
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		_ = os.MkdirAll(dir, os.ModePerm)
	}

	DB = openDB(cfg.DBPath)

	// 结构迁移（含 articles 表索引重建）
	if err := Migrate(DB, cfg.DBPath); err != nil {
		log.Fatalf("Failed to migrate database: %v", err)
	}
}

// openDB 打开数据库并配置连接池与 PRAGMA。
// 优先使用 DSN 参数让每个连接都带上 busy_timeout，避免并发抓取时出现 database is locked。
func openDB(dbPath string) *gorm.DB {
	dsn := dbPath + "?_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"

	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		// DSN 参数不被支持时回退到最简形式，保证服务仍能启动
		log.Printf("Warning: 带 PRAGMA 的数据库连接失败(%v)，回退到默认连接", err)
		db, err = gorm.Open(sqlite.Open(dbPath), &gorm.Config{
			Logger: logger.Default.LogMode(logger.Warn),
		})
		if err != nil {
			log.Fatalf("Failed to connect to database: %v", err)
		}
	}

	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(8)
		sqlDB.SetMaxIdleConns(4)
		sqlDB.SetConnMaxLifetime(0)
	}

	// 兜底：即便 DSN 参数未生效也尽量让当前连接可用
	if err := db.Exec("PRAGMA busy_timeout = 10000").Error; err != nil {
		log.Printf("Warning: 设置 busy_timeout 失败: %v", err)
	}

	return db
}

// Migrate 执行数据库结构迁移。
// 顺序很重要：先处理历史遗留的 articles 全局 guid 唯一索引，再走 AutoMigrate。
func Migrate(db *gorm.DB, dbPath string) error {
	if hasLegacyGUIDIndex(db) {
		log.Println("[Migrate] 检测到 articles.guid 全局唯一索引，开始重建为 (feed_id, guid) 复合唯一索引")
		if backup, err := backupDatabase(db, dbPath); err != nil {
			log.Printf("[Migrate] 备份数据库失败: %v（继续执行迁移）", err)
		} else {
			log.Printf("[Migrate] 已备份数据库到 %s", backup)
		}
		if err := rebuildArticleTable(db); err != nil {
			return fmt.Errorf("重建 articles 表失败: %w", err)
		}
	}

	if err := db.AutoMigrate(&Folder{}, &Feed{}, &Article{}, &ArticleTombstone{}, &Setting{}); err != nil {
		return err
	}

	// 清洗历史数据：把空的 last_error 归一化，避免前端展示异常
	db.Exec("UPDATE feeds SET last_error = '' WHERE last_error IS NULL")

	// 老库补齐 has_synced：抓取过或已有文章的订阅都视为已同步，
	// 避免升级后第一次抓取把新文章误标为已读
	db.Exec("UPDATE feeds SET has_synced = 1 WHERE has_synced = 0 AND (last_fetch > ? OR id IN (SELECT feed_id FROM articles))", time.Time{})

	log.Println("[Migrate] 数据库结构迁移完成")
	return nil
}

// hasLegacyGUIDIndex 判断 articles 表上是否存在单列（guid）唯一索引
func hasLegacyGUIDIndex(db *gorm.DB) bool {
	if !db.Migrator().HasTable("articles") {
		return false
	}

	rows, err := db.Raw("PRAGMA index_list('articles')").Rows()
	if err != nil {
		log.Printf("[Migrate] 读取索引列表失败: %v", err)
		return false
	}
	defer rows.Close()

	type idxInfo struct {
		name   string
		unique int
	}
	var uniques []idxInfo
	for rows.Next() {
		var (
			seq, unique, partial int
			name, origin         string
		)
		if err := rows.Scan(&seq, &name, &unique, &origin, &partial); err != nil {
			return false
		}
		if unique == 1 {
			uniques = append(uniques, idxInfo{name: name, unique: unique})
		}
	}

	for _, idx := range uniques {
		cols, err := indexColumns(db, idx.name)
		if err != nil {
			continue
		}
		// 单列且列为 guid → 历史遗留索引
		if len(cols) == 1 && strings.EqualFold(cols[0], "guid") {
			return true
		}
	}
	return false
}

// indexColumns 返回某个索引包含的列名
func indexColumns(db *gorm.DB, indexName string) ([]string, error) {
	rows, err := db.Raw(fmt.Sprintf("PRAGMA index_info('%s')", strings.ReplaceAll(indexName, "'", "''"))).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cols []string
	for rows.Next() {
		var seqno, cid int
		var name string
		if err := rows.Scan(&seqno, &cid, &name); err != nil {
			return nil, err
		}
		cols = append(cols, name)
	}
	return cols, nil
}

// articleColumns 目标表的列顺序，用于迁移时按交集复制数据
var articleColumns = []string{"id", "feed_id", "guid", "title", "link", "pub_date", "description", "is_read", "is_starred"}

// rebuildArticleTable 把 articles 重命名为旧表 → AutoMigrate 建新表 → 复制数据 → 删除旧表
func rebuildArticleTable(db *gorm.DB) error {
	const legacy = "articles_legacy_guid"

	// 极端情况下上一次迁移中断，先清理残留
	if db.Migrator().HasTable(legacy) {
		legacyCols := tableColumns(db, legacy)
		if err := copyArticles(db, legacy, legacyCols); err != nil {
			return err
		}
		if err := db.Exec("DROP TABLE IF EXISTS " + legacy).Error; err != nil {
			return err
		}
	}

	if err := db.Exec("ALTER TABLE articles RENAME TO " + legacy).Error; err != nil {
		return err
	}

	// SQLite 的 RENAME 不会重命名索引，旧表上的索引仍然占用原来的名字，
	// 直接 AutoMigrate 会因为「index idx_articles_feed_id already exists」失败。
	// 数据复制不依赖这些索引，先删掉，新表会由 AutoMigrate 重新建好。
	if err := dropTableIndexes(db, legacy); err != nil {
		return err
	}

	// 重建标准结构（含复合唯一索引）
	if err := db.AutoMigrate(&Article{}); err != nil {
		return err
	}

	legacyCols := tableColumns(db, legacy)
	if len(legacyCols) == 0 {
		log.Printf("[Migrate] 旧表 %s 无可用列，跳过数据复制", legacy)
		return db.Exec("DROP TABLE IF EXISTS " + legacy).Error
	}

	if err := copyArticles(db, legacy, legacyCols); err != nil {
		return err
	}

	if err := db.Exec("DROP TABLE IF EXISTS " + legacy).Error; err != nil {
		return err
	}

	var count int64
	db.Model(&Article{}).Count(&count)
	log.Printf("[Migrate] articles 表重建完成，共迁移 %d 篇文章", count)
	return nil
}

// dropTableIndexes 删除表上用 CREATE INDEX 建的索引，避免重建表时索引名冲突。
// sqlite_autoindex_*（由 UNIQUE/主键约束隐式创建）不能也不需要在 SQLite 里显式删除。
func dropTableIndexes(db *gorm.DB, table string) error {
	rows, err := db.Raw(fmt.Sprintf("PRAGMA index_list('%s')", strings.ReplaceAll(table, "'", "''"))).Rows()
	if err != nil {
		return err
	}

	var names []string
	for rows.Next() {
		var (
			seq, unique, partial int
			name, origin         string
		)
		if err := rows.Scan(&seq, &name, &unique, &origin, &partial); err != nil {
			rows.Close()
			return err
		}
		// origin: "c" = CREATE INDEX，"u" = UNIQUE 约束，"pk" = 主键
		if origin == "c" && !strings.HasPrefix(name, "sqlite_autoindex") {
			names = append(names, name)
		}
	}
	rows.Close()

	for _, name := range names {
		quoted := `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
		if err := db.Exec("DROP INDEX IF EXISTS " + quoted).Error; err != nil {
			return fmt.Errorf("删除旧索引 %s 失败: %w", name, err)
		}
		log.Printf("[Migrate] 已删除旧表索引 %s（新表会重建）", name)
	}
	return nil
}

// tableColumns 读取表的列名
func tableColumns(db *gorm.DB, table string) []string {
	rows, err := db.Raw(fmt.Sprintf("PRAGMA table_info('%s')", strings.ReplaceAll(table, "'", "''"))).Rows()
	if err != nil {
		log.Printf("[Migrate] 读取 %s 列信息失败: %v", table, err)
		return nil
	}
	defer rows.Close()

	var cols []string
	for rows.Next() {
		var (
			cid, notnull, pk int
			name, ctype      string
			dflt             interface{}
		)
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return nil
		}
		cols = append(cols, name)
	}
	return cols
}

// copyArticles 按新旧表列的交集复制数据，复合唯一索引冲突时忽略（保留 id 最小的一条）
func copyArticles(db *gorm.DB, from string, fromCols []string) error {
	existing := make(map[string]bool, len(fromCols))
	for _, c := range fromCols {
		existing[strings.ToLower(c)] = true
	}

	var cols []string
	for _, c := range articleColumns {
		if existing[strings.ToLower(c)] {
			cols = append(cols, c)
		}
	}
	if len(cols) == 0 {
		return fmt.Errorf("源表 %s 与目标表没有共同列", from)
	}

	quoted := make([]string, len(cols))
	for i, c := range cols {
		quoted[i] = `"` + c + `"`
	}
	stmt := fmt.Sprintf(
		"INSERT OR IGNORE INTO articles (%s) SELECT %s FROM %s ORDER BY id",
		strings.Join(quoted, ", "), strings.Join(quoted, ", "), from,
	)
	if err := db.Exec(stmt).Error; err != nil {
		return fmt.Errorf("复制文章数据失败: %w", err)
	}
	return nil
}

// backupDatabase 在结构变更前做一次全库备份，使用 VACUUM INTO，失败时回退为文件拷贝
func backupDatabase(db *gorm.DB, dbPath string) (string, error) {
	backup := fmt.Sprintf("%s.bak-%s", dbPath, time.Now().Format("20060102-150405"))

	if err := db.Exec(fmt.Sprintf("VACUUM INTO '%s'", strings.ReplaceAll(backup, "'", "''"))).Error; err == nil {
		return backup, nil
	}

	// 回退：直接复制文件
	src, err := os.Open(dbPath)
	if err != nil {
		return "", err
	}
	defer src.Close()

	dst, err := os.Create(backup)
	if err != nil {
		return "", err
	}
	defer dst.Close()

	if _, err := dst.ReadFrom(src); err != nil {
		return "", err
	}
	return backup, nil
}
