package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"rss-tracker-backend/internal/database"
	"rss-tracker-backend/internal/service"
	"rss-tracker-backend/utils"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const maxBackupBytes = 50 << 20

// dbFilePath 返回当前 SQLite 主库文件路径。
func (h *Handler) dbFilePath() string {
	if h.Config != nil && strings.TrimSpace(h.Config.DBPath) != "" {
		return h.Config.DBPath
	}
	var rows []struct {
		Seq  int
		Name string
		File string
	}
	if err := h.DB.Raw("PRAGMA database_list").Scan(&rows).Error; err == nil {
		for _, row := range rows {
			if row.Name == "main" && strings.TrimSpace(row.File) != "" {
				return row.File
			}
		}
	}
	return ""
}

// ExportBackup 导出完整 JSON 备份（不含账号密码与 API 令牌）。
func (h *Handler) ExportBackup(c *gin.Context) {
	payload, err := service.ExportBackup(h.DB, h.currentSettings())
	if err != nil {
		fail(c, http.StatusInternalServerError, "导出备份失败: "+err.Error(), "api.errors.exportBackupFailed", map[string]any{"detail": err.Error()})
		return
	}
	payload.AppVersion = versionOrDev(h.Version)
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		fail(c, http.StatusInternalServerError, "导出备份失败", "api.errors.exportBackupFailed", nil)
		return
	}
	filename := fmt.Sprintf("rss-tracker-backup-%s.json", time.Now().Format("20060102-150405"))
	c.Header("Content-Type", "application/json; charset=utf-8")
	c.Header("Content-Disposition", "attachment; filename="+filename)
	c.Data(http.StatusOK, "application/json; charset=utf-8", data)
}

func readBackupPayload(c *gin.Context) (*service.BackupPayload, string, string) {
	contentType := strings.ToLower(c.ContentType())
	var data []byte
	if strings.HasPrefix(contentType, "application/json") {
		body := http.MaxBytesReader(c.Writer, c.Request.Body, maxBackupBytes+1)
		raw, err := io.ReadAll(body)
		if err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				return nil, "备份文件过大", "api.errors.fileTooLarge"
			}
			return nil, "读取备份失败", "api.errors.readFileFailed"
		}
		data = raw
	} else {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBackupBytes+1<<20)
		file, err := c.FormFile("file")
		if err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) || strings.Contains(err.Error(), "request body too large") {
				return nil, "备份文件过大", "api.errors.fileTooLarge"
			}
			return nil, "请上传 JSON 备份文件", "api.errors.uploadBackupRequired"
		}
		if file.Size > maxBackupBytes {
			return nil, "备份文件过大", "api.errors.fileTooLarge"
		}
		f, err := file.Open()
		if err != nil {
			return nil, "无法读取备份文件", "api.errors.readFileFailed"
		}
		defer f.Close()
		raw, err := io.ReadAll(io.LimitReader(f, maxBackupBytes+1))
		if err != nil {
			return nil, "读取备份失败", "api.errors.readFileFailed"
		}
		if len(raw) > maxBackupBytes {
			return nil, "备份文件过大", "api.errors.fileTooLarge"
		}
		data = raw
	}
	var payload service.BackupPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, "备份文件不是有效的 JSON: " + err.Error(), "api.errors.invalidBackup"
	}
	return &payload, "", ""
}

// ImportBackup 覆盖恢复 JSON 备份，恢复前自动生成当前数据库快照。
func (h *Handler) ImportBackup(c *gin.Context) {
	if service.IsFetchRunning() {
		fail(c, http.StatusConflict, "已有刷新任务在进行中，请稍后再试", "api.fetch.alreadyRunning", nil)
		return
	}
	payload, msg, key := readBackupPayload(c)
	if key != "" {
		fail(c, http.StatusBadRequest, msg, key, nil)
		return
	}
	if err := service.ValidateBackup(payload); err != nil {
		fail(c, http.StatusBadRequest, err.Error(), "api.errors.invalidBackup", map[string]any{"detail": err.Error()})
		return
	}
	dbPath := h.dbFilePath()
	if dbPath == "" {
		fail(c, http.StatusInternalServerError, "无法确定数据库路径，无法自动备份", "api.errors.backupFailed", nil)
		return
	}
	backupPath, err := database.BackupDatabase(h.DB, dbPath, "bak-restore")
	if err != nil {
		fail(c, http.StatusInternalServerError, "恢复前自动备份失败: "+err.Error(), "api.errors.backupFailed", map[string]any{"detail": err.Error()})
		return
	}
	utils.Infof("[Backup] 恢复前已自动备份数据库到 %s", backupPath)
	previous := h.currentSettings()
	counts, err := service.RestoreBackup(h.DB, payload)
	if err != nil {
		fail(c, http.StatusInternalServerError, "恢复备份失败: "+err.Error(), "api.errors.restoreBackupFailed", map[string]any{"detail": err.Error()})
		return
	}
	if h.Settings != nil {
		if saved, updateErr := h.Settings.Update(payload.Settings); updateErr != nil {
			utils.Warnf("[Backup] 恢复后更新设置缓存失败: %v", updateErr)
		} else {
			service.ConfigureConcurrency(saved.FetchConcurrency)
			if saved.FetchInterval != previous.FetchInterval && h.Scheduler != nil {
				if err := h.Scheduler.UpdateFetchInterval(saved.FetchInterval); err != nil {
					utils.Warnf("[Backup] 恢复后重排抓取任务失败: %v", err)
				}
			}
		}
	}
	backupName := filepath.Base(backupPath)
	c.JSON(http.StatusOK, withMessage(gin.H{
		"code":    200,
		"message": "备份已恢复",
		"data": gin.H{
			"folders":       counts.Folders,
			"feeds":         counts.Feeds,
			"articles":      counts.Articles,
			"tombstones":    counts.Tombstones,
			"rules":         counts.Rules,
			"saved_filters": counts.SavedFilters,
			"backup_file":   backupName,
		},
	}, "api.backup.restored", map[string]any{
		"feeds":    counts.Feeds,
		"articles": counts.Articles,
	}))
}
