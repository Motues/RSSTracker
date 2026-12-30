package database

import (
	"fmt"
	"os"
	"path/filepath"
	"rss-tracker-backend/config"
	"rss-tracker-backend/utils"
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
		utils.Fatalf("Failed to migrate database: %v", err)
	}
}

// Close 关闭数据库连接（优雅退出时调用）。
func Close() error {
	if DB == nil {
		return nil
	}
	sqlDB, err := DB.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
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
		utils.Warnf("带 PRAGMA 的数据库连接失败(%v)，回退到默认连接", err)
		db, err = gorm.Open(sqlite.Open(dbPath), &gorm.Config{
			Logger: logger.Default.LogMode(logger.Warn),
		})
		if err != nil {
			utils.Fatalf("Failed to connect to database: %v", err)
		}
	}

	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(8)
		sqlDB.SetMaxIdleConns(4)
		sqlDB.SetConnMaxLifetime(0)
	}

	// 兜底：即便 DSN 参数未生效也尽量让当前连接可用
	if err := db.Exec("PRAGMA busy_timeout = 10000").Error; err != nil {
		utils.Warnf("设置 busy_timeout 失败: %v", err)
	}

	return db
}

// Migrate 执行数据库结构迁移。
// 顺序很重要：先处理历史遗留的 articles 全局 guid 唯一索引，再走 AutoMigrate。
func Migrate(db *gorm.DB, dbPath string) error {
	if hasLegacyGUIDIndex(db) {
		utils.Infof("[Migrate] 检测到 articles.guid 全局唯一索引，开始重建为 (feed_id, guid) 复合唯一索引")
		if backup, err := backupDatabase(db, dbPath); err != nil {
			utils.Warnf("[Migrate] 备份数据库失败: %v（继续执行迁移）", err)
		} else {
			utils.Infof("[Migrate] 已备份数据库到 %s", backup)
		}
		if err := rebuildArticleTable(db); err != nil {
			return fmt.Errorf("重建 articles 表失败: %w", err)
		}
	}

	if err := db.AutoMigrate(&Folder{}, &Feed{}, &Article{}, &ArticleTombstone{}, &Setting{},
		&Rule{}, &FeedFetchHistory{}, &SavedFilter{}, &APIToken{}); err != nil {
		return err
	}

	// 时间语义统一为 UTC（先备份再改历史数据）
	if err := migrateTimesToUTC(db, dbPath); err != nil {
		return err
	}

	// FTS5 全文索引（trigram；不可用时自动回退 LIKE，不阻塞启动）
	if err := SetupFTS(db); err != nil {
		utils.Warnf("[Migrate] 初始化 FTS5 索引失败（将回退 LIKE 搜索）: %v", err)
	}

	// 复合索引走手写迁移，避免依赖 AutoMigrate 的索引推断
	if err := ensureIndexes(db); err != nil {
		return err
	}

	// 清洗历史数据：把空的 last_error 归一化，避免前端展示异常
	db.Exec("UPDATE feeds SET last_error = '' WHERE last_error IS NULL")

	// 老库补齐 has_synced：抓取过或已有文章的订阅都视为已同步，
	// 避免升级后第一次抓取把新文章误标为已读
	db.Exec("UPDATE feeds SET has_synced = 1 WHERE has_synced = 0 AND (last_fetch > ? OR id IN (SELECT feed_id FROM articles))", time.Time{})

	utils.Infof("[Migrate] 数据库结构迁移完成")
	return nil
}

// timeColumn 需要统一为 UTC 的时间列。
type timeColumn struct {
	table  string
	column string
}

// migrateTimesToUTC 把历史数据中带非 UTC 时区偏移的时间统一转成 UTC 文本，
// 这样排序、游标、范围查询和清理都可以用同一套 UTC 文本比较。
func migrateTimesToUTC(db *gorm.DB, dbPath string) error {
	columns := []timeColumn{
		{"articles", "pub_date"},
		{"article_tombstones", "removed_at"},
		{"feeds", "last_fetch"},
		{"feeds", "last_fetch_attempt"},
		{"feeds", "next_fetch_at"},
	}

	needs := false
	for _, tc := range columns {
		var count int64
		query := fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE %s IS NOT NULL AND CAST(%s AS TEXT) NOT LIKE '%%+00:00'", tc.table, tc.column, tc.column)
		if err := db.Raw(query).Scan(&count).Error; err == nil && count > 0 {
			needs = true
			break
		}
	}
	if !needs {
		return nil
	}

	utils.Infof("[Migrate] 检测到非 UTC 时间数据，开始统一转换为 UTC")
	if backup, err := backupDatabase(db, dbPath); err != nil {
		utils.Warnf("[Migrate] 备份数据库失败: %v（继续执行迁移）", err)
	} else {
		utils.Infof("[Migrate] 已备份数据库到 %s", backup)
	}

	return db.Transaction(func(tx *gorm.DB) error {
		for _, tc := range columns {
			if !tx.Migrator().HasTable(tc.table) {
				continue
			}
			rows, err := tx.Raw(fmt.Sprintf("SELECT id, CAST(%s AS TEXT) FROM %s", tc.column, tc.table)).Rows()
			if err != nil {
				return err
			}
			type timeRow struct {
				id  uint
				raw string
			}
			var items []timeRow
			for rows.Next() {
				var item timeRow
				var raw *string
				if err := rows.Scan(&item.id, &raw); err != nil {
					rows.Close()
					return err
				}
				if raw != nil {
					item.raw = *raw
				}
				items = append(items, item)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}

			updated := 0
			for _, item := range items {
				if item.raw == "" {
					continue
				}
				parsed, ok := parseStoredTime(item.raw)
				if !ok {
					utils.Warnf("[Migrate] 无法解析 %s.%s 的时间 %q，跳过", tc.table, tc.column, item.raw)
					continue
				}
				if _, offset := parsed.Zone(); offset == 0 && parsed.Location() == time.UTC {
					continue
				}
				if err := tx.Exec(fmt.Sprintf("UPDATE %s SET %s = ? WHERE id = ?", tc.table, tc.column), parsed.UTC(), item.id).Error; err != nil {
					return err
				}
				updated++
			}
			if updated > 0 {
				utils.Infof("[Migrate] 已把 %s.%s 的 %d 行转换为 UTC", tc.table, tc.column, updated)
			}
		}
		return nil
	})
}

// parseStoredTime 解析 SQLite 驱动支持的时间文本格式。
func parseStoredTime(value string) (time.Time, bool) {
	layouts := []string{
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02T15:04:05.999999999-07:00",
		time.RFC3339Nano,
		"2006-01-02 15:04:05.999999999",
		"2006-01-02T15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04",
		"2006-01-02T15:04",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

// ensureIndexes 创建高频查询需要的复合索引。
func ensureIndexes(db *gorm.DB) error {
	statements := []string{
		"CREATE INDEX IF NOT EXISTS idx_articles_pubdate_id ON articles(pub_date, id)",
		"CREATE INDEX IF NOT EXISTS idx_articles_read_pubdate_id ON articles(is_read, pub_date, id)",
		"CREATE INDEX IF NOT EXISTS idx_articles_feed_read_pubdate_id ON articles(feed_id, is_read, pub_date, id)",
		"CREATE INDEX IF NOT EXISTS idx_articles_starred_pubdate_id ON articles(is_starred, pub_date, id)",
		"CREATE INDEX IF NOT EXISTS idx_articles_ignored_pubdate_id ON articles(is_ignored, pub_date, id)",
		"CREATE INDEX IF NOT EXISTS idx_feeds_folder_sort ON feeds(folder_id, sort_order)",
	}
	for _, stmt := range statements {
		if err := db.Exec(stmt).Error; err != nil {
			return fmt.Errorf("创建索引失败(%s): %w", stmt, err)
		}
	}
	return nil
}

// hasLegacyGUIDIndex 判断 articles 表上是否存在单列（guid）唯一索引
func hasLegacyGUIDIndex(db *gorm.DB) bool {
	if !db.Migrator().HasTable("articles") {
		return false
	}

	rows, err := db.Raw("PRAGMA index_list('articles')").Rows()
	if err != nil {
		utils.Warnf("[Migrate] 读取索引列表失败: %v", err)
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
var articleColumns = []string{"id", "feed_id", "guid", "title", "link", "pub_date", "description", "is_read", "is_starred",
	"author", "is_ignored", "highlight_label", "highlight_color", "ignored_rule_id", "highlight_rule_id"}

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
		utils.Warnf("[Migrate] 旧表 %s 无可用列，跳过数据复制", legacy)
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
	utils.Infof("[Migrate] articles 表重建完成，共迁移 %d 篇文章", count)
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
		utils.Infof("[Migrate] 已删除旧表索引 %s（新表会重建）", name)
	}
	return nil
}

// tableColumns 读取表的列名
func tableColumns(db *gorm.DB, table string) []string {
	rows, err := db.Raw(fmt.Sprintf("PRAGMA table_info('%s')", strings.ReplaceAll(table, "'", "''"))).Rows()
	if err != nil {
		utils.Warnf("[Migrate] 读取 %s 列信息失败: %v", table, err)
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
	return BackupDatabase(db, dbPath, "bak")
}

// BackupDatabase 使用 VACUUM INTO 生成一份全库快照（失败时回退为文件拷贝）。
// tag 用于区分备份类型（如 bak、bak-restore），行为 rss.db.<tag>-<时间戳>。
func BackupDatabase(db *gorm.DB, dbPath, tag string) (string, error) {
	if strings.TrimSpace(dbPath) == "" {
		return "", fmt.Errorf("数据库路径为空")
	}
	if strings.TrimSpace(tag) == "" {
		tag = "bak"
	}
	base := fmt.Sprintf("%s.%s-%s", dbPath, tag, time.Now().Format("20060102-150405"))
	backup := base
	if _, err := os.Stat(backup); err == nil {
		backup = fmt.Sprintf("%s-%d", base, time.Now().UnixNano())
	}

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
