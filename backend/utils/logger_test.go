package utils

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRotatingFileRotatesAndPrunes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "access.log")
	rf, err := newRotatingFile(path, 1, 2, 30)
	if err != nil {
		t.Fatalf("new rotating file: %v", err)
	}
	defer rf.Close()

	chunk := strings.Repeat("x", 600*1024)
	for i := 0; i < 4; i++ {
		if _, err := rf.Write([]byte(chunk + "\n")); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	backups, _ := filepath.Glob(path + ".*")
	if len(backups) == 0 {
		t.Fatal("expected rotated backup files")
	}
	if len(backups) > 2 {
		t.Fatalf("expected at most 2 backups, got %d", len(backups))
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() == 0 || info.Size() > 1<<20+1024 {
		t.Fatalf("current log file unexpected: info=%v err=%v", info, err)
	}
}

func TestInitLoggerWithUnwritableFileFallsBack(t *testing.T) {
	// 目录路径作为文件时打开失败，应降级为仅 stdout 而不是崩溃
	err := InitLogger(LogOptions{Level: "debug", File: t.TempDir()})
	if err == nil {
		t.Fatal("expected error when log file is a directory")
	}
	Infof("fallback logging still works")
	CloseLogger()
}
