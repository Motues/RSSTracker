package utils

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// LogLevel 日志级别。低于配置级别的内容不会输出。
type LogLevel int

const (
	LevelDebug LogLevel = iota
	LevelInfo
	LevelWarn
	LevelError
)

// LogOptions 日志初始化参数。
type LogOptions struct {
	Level      string
	File       string
	MaxSizeMB  int
	MaxBackups int
	MaxAgeDays int
}

// rotatingFile 按大小轮转的日志文件写入器，避免日志无限增长。
type rotatingFile struct {
	mu         sync.Mutex
	path       string
	maxBytes   int64
	maxBackups int
	maxAge     time.Duration
	file       *os.File
	size       int64
}

func newRotatingFile(path string, maxSizeMB, maxBackups, maxAgeDays int) (*rotatingFile, error) {
	if maxSizeMB <= 0 {
		maxSizeMB = 10
	}
	if maxBackups < 0 {
		maxBackups = 0
	}
	if maxAgeDays <= 0 {
		maxAgeDays = 30
	}
	path = filepath.Clean(path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	rf := &rotatingFile{
		path:       path,
		maxBytes:   int64(maxSizeMB) << 20,
		maxBackups: maxBackups,
		maxAge:     time.Duration(maxAgeDays) * 24 * time.Hour,
	}
	if err := rf.openLocked(); err != nil {
		return nil, err
	}
	return rf, nil
}

func (r *rotatingFile) openLocked() error {
	f, err := os.OpenFile(r.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	r.file = f
	if info, err := f.Stat(); err == nil {
		r.size = info.Size()
	} else {
		r.size = 0
	}
	return nil
}

func (r *rotatingFile) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.file == nil {
		return 0, os.ErrClosed
	}
	if r.size > 0 && r.size+int64(len(p)) > r.maxBytes {
		r.rotateLocked()
	}
	n, err := r.file.Write(p)
	r.size += int64(n)
	return n, err
}

func (r *rotatingFile) rotateLocked() {
	if r.file != nil {
		_ = r.file.Close()
		r.file = nil
	}
	backup := fmt.Sprintf("%s.%s", r.path, time.Now().Format("20060102-150405"))
	if _, err := os.Stat(backup); err == nil {
		backup = fmt.Sprintf("%s.%d", backup, time.Now().Nanosecond())
	}
	_ = os.Rename(r.path, backup)
	_ = r.openLocked()
	r.pruneLocked()
}

// pruneLocked 清理超出数量或保留天数的历史文件。
func (r *rotatingFile) pruneLocked() {
	dir := filepath.Dir(r.path)
	base := filepath.Base(r.path) + "."
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type backupInfo struct {
		path    string
		modTime time.Time
	}
	var backups []backupInfo
	now := time.Now()
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), base) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if r.maxAge > 0 && now.Sub(info.ModTime()) > r.maxAge {
			_ = os.Remove(filepath.Join(dir, entry.Name()))
			continue
		}
		backups = append(backups, backupInfo{path: filepath.Join(dir, entry.Name()), modTime: info.ModTime()})
	}
	sort.Slice(backups, func(i, j int) bool { return backups[i].modTime.After(backups[j].modTime) })
	for i := r.maxBackups; i < len(backups); i++ {
		_ = os.Remove(backups[i].path)
	}
}

func (r *rotatingFile) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.file == nil {
		return nil
	}
	err := r.file.Close()
	r.file = nil
	return err
}

// Logger 同时写 stdout 与可选文件的轻量分级日志器。
type Logger struct {
	mu      sync.Mutex
	level   LogLevel
	writers []io.Writer
	file    *rotatingFile
}

var stdLogger = &Logger{level: LevelInfo, writers: []io.Writer{os.Stdout}}

// parseLogLevel 解析 LOG_LEVEL，未知值回退 info。
func parseLogLevel(value string) LogLevel {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "debug":
		return LevelDebug
	case "warn", "warning":
		return LevelWarn
	case "error":
		return LevelError
	default:
		return LevelInfo
	}
}

// InitLogger 初始化日志系统：始终输出到 stdout，LOG_FILE 非空时同时写文件并按大小轮转。
// 日志文件无法创建时降级为仅 stdout，返回错误供调用方记录，不会阻塞启动。
func InitLogger(opts LogOptions) error {
	logger := &Logger{level: parseLogLevel(opts.Level), writers: []io.Writer{os.Stdout}}
	var initErr error
	if strings.TrimSpace(opts.File) != "" {
		rf, err := newRotatingFile(opts.File, opts.MaxSizeMB, opts.MaxBackups, opts.MaxAgeDays)
		if err != nil {
			initErr = fmt.Errorf("打开日志文件 %s 失败，已降级为仅输出 stdout: %w", opts.File, err)
		} else {
			logger.file = rf
			logger.writers = append(logger.writers, rf)
		}
	}

	stdLogger.mu.Lock()
	oldFile := stdLogger.file
	stdLogger.level = logger.level
	stdLogger.writers = logger.writers
	stdLogger.file = logger.file
	stdLogger.mu.Unlock()
	if oldFile != nil {
		_ = oldFile.Close()
	}
	return initErr
}

// CloseLogger 关闭日志文件。
func CloseLogger() {
	stdLogger.mu.Lock()
	defer stdLogger.mu.Unlock()
	if stdLogger.file != nil {
		_ = stdLogger.file.Close()
		stdLogger.file = nil
	}
	stdLogger.writers = []io.Writer{os.Stdout}
}

func (l *Logger) write(level LogLevel, tag, format string, args ...any) {
	l.mu.Lock()
	writers := l.writers
	threshold := l.level
	l.mu.Unlock()
	if level < threshold {
		return
	}
	msg := fmt.Sprintf(format, args...)
	_, file, line, ok := runtime.Caller(2)
	caller := ""
	if ok {
		caller = fmt.Sprintf(" %s:%d", filepath.Base(file), line)
	}
	out := fmt.Sprintf("%s [%s]%s %s\n", time.Now().Format("2006/01/02 15:04:05"), tag, caller, msg)
	for _, w := range writers {
		_, _ = io.WriteString(w, out)
	}
}

func Debugf(format string, args ...any) { stdLogger.write(LevelDebug, "DEBUG", format, args...) }
func Infof(format string, args ...any)  { stdLogger.write(LevelInfo, "INFO", format, args...) }
func Warnf(format string, args ...any)  { stdLogger.write(LevelWarn, "WARN", format, args...) }
func Errorf(format string, args ...any) { stdLogger.write(LevelError, "ERROR", format, args...) }

// Accessf 输出访问日志（与业务日志分开打标）。
func Accessf(format string, args ...any) { stdLogger.write(LevelInfo, "ACCESS", format, args...) }

// Fatalf 输出错误后退出进程。
func Fatalf(format string, args ...any) {
	stdLogger.write(LevelError, "FATAL", format, args...)
	os.Exit(1)
}

// NewWriter 返回与业务日志相同输出目标的 io.Writer（用于接管 Gin 内部日志）。
func NewWriter() io.Writer {
	return &loggerWriter{}
}

type loggerWriter struct{}

func (w *loggerWriter) Write(p []byte) (int, error) {
	msg := strings.TrimRight(string(p), "\n")
	if msg != "" {
		stdLogger.write(LevelInfo, "GIN", "%s", msg)
	}
	return len(p), nil
}
