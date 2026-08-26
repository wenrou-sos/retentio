package service

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"retentio/internal/store"
)

// newTestStore 打开一个隔离的临时文件数据库，并在测试结束后关闭。
func newTestStore(t *testing.T) *store.Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "retentio-test.db")
	database, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("打开测试数据库失败: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return database
}

// fixedTime 返回测试使用的固定时间。
func fixedTime() time.Time {
	return time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
}
