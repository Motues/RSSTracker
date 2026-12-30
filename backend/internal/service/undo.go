package service

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
	"time"

	"rss-tracker-backend/internal/database"

	"gorm.io/gorm"
)

// UndoTTL 撤销令牌有效期
const UndoTTL = 60 * time.Second

// ErrUndoExpired 撤销令牌不存在或已过期
var ErrUndoExpired = errors.New("undo token expired or not found")

type undoEntry struct {
	field      string
	value      bool
	articleIDs []uint
	expiresAt  time.Time
}

var undoStore = struct {
	sync.Mutex
	entries map[string]*undoEntry
}{entries: make(map[string]*undoEntry)}

func normalizeUndoField(field string) (string, bool) {
	switch field {
	case "is_read", "is_starred":
		return field, true
	default:
		return "", false
	}
}

func pruneUndoLocked(now time.Time) {
	for token, entry := range undoStore.entries {
		if now.After(entry.expiresAt) {
			delete(undoStore.entries, token)
		}
	}
}

// CreateArticleUndo 记录一批文章字段修改前的值并返回撤销令牌。
// field 仅支持 is_read / is_starred；ids 为空时返回空令牌。
func CreateArticleUndo(field string, value bool, ids []uint) string {
	field, ok := normalizeUndoField(field)
	if !ok || len(ids) == 0 {
		return ""
	}
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	token := hex.EncodeToString(buf)
	idsCopy := make([]uint, len(ids))
	copy(idsCopy, ids)
	now := time.Now().UTC()
	undoStore.Lock()
	pruneUndoLocked(now)
	undoStore.entries[token] = &undoEntry{
		field:      field,
		value:      value,
		articleIDs: idsCopy,
		expiresAt:  now.Add(UndoTTL),
	}
	undoStore.Unlock()
	return token
}

// ConsumeArticleUndo 消费撤销令牌并恢复对应文章字段，返回受影响文章数。
func ConsumeArticleUndo(db *gorm.DB, token string) (int64, error) {
	undoStore.Lock()
	pruneUndoLocked(time.Now().UTC())
	entry, ok := undoStore.entries[token]
	if ok {
		delete(undoStore.entries, token)
	}
	undoStore.Unlock()
	if !ok || entry == nil {
		return 0, ErrUndoExpired
	}

	var affected int64
	const chunk = 500
	err := db.Transaction(func(tx *gorm.DB) error {
		for start := 0; start < len(entry.articleIDs); start += chunk {
			end := min(start+chunk, len(entry.articleIDs))
			ids := entry.articleIDs[start:end]
			res := tx.Model(&database.Article{}).Where("id IN ?", ids).Update(entry.field, entry.value)
			if res.Error != nil {
				return res.Error
			}
			affected += res.RowsAffected
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	if entry.field == "is_read" {
		if err := RecalibrateUnreadCounts(db); err != nil {
			return affected, err
		}
	}
	return affected, nil
}

// UndoTTLSeconds 返回撤销令牌有效秒数（前端展示用）
func UndoTTLSeconds() int { return int(UndoTTL / time.Second) }
