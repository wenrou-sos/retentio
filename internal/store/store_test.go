package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"retentio/internal/domain"
)

func TestMigrationsAreIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "retentio.db")
	database, err := Open(context.Background(), path)
	if err != nil {
		t.Fatalf("首次打开失败: %v", err)
	}
	if err := database.Close(); err != nil {
		t.Fatalf("关闭失败: %v", err)
	}
	reopened, err := Open(context.Background(), path)
	if err != nil {
		t.Fatalf("重复打开应成功: %v", err)
	}
	defer reopened.Close()
	if err := reopened.Ping(context.Background()); err != nil {
		t.Fatalf("重复打开后连通性校验失败: %v", err)
	}
}

func TestCreatePurgeJobRejectsDuplicateIdempotencyKey(t *testing.T) {
	database := newTestStore(t)
	ctx := context.Background()
	now := time.Now()
	job, err := domain.NewPurgeJob("ast_1", "pol_1", now, "same-key", 3, now)
	if err != nil {
		t.Fatalf("创建任务失败: %v", err)
	}
	if err := database.CreatePurgeJob(ctx, *job); err != nil {
		t.Fatalf("首次写入失败: %v", err)
	}
	duplicate, _ := domain.NewPurgeJob("ast_2", "pol_2", now, "same-key", 3, now)
	err = database.CreatePurgeJob(ctx, *duplicate)
	if !domain.IsKind(err, domain.ErrConflict) {
		t.Fatalf("重复幂等键应返回冲突错误，实际: %v", err)
	}
}

func TestWithinTxRollsBackOnError(t *testing.T) {
	database := newTestStore(t)
	ctx := context.Background()
	err := database.WithinTx(ctx, func(repo Repository) error {
		asset, err := domain.NewDataAsset("事务资产", domain.ClassificationPublic, nil, "owner", time.Now())
		if err != nil {
			return err
		}
		if err := repo.CreateAsset(ctx, *asset); err != nil {
			return err
		}
		return domain.NewValidationError("故意回滚")
	})
	if err == nil {
		t.Fatal("应返回错误")
	}
	assets, err := database.ListAssets(ctx, AssetFilter{})
	if err != nil {
		t.Fatalf("查询资产失败: %v", err)
	}
	if len(assets) != 0 {
		t.Fatalf("事务应回滚，实际仍有 %d 条资产", len(assets))
	}
}

func TestUpdateAssetVersionConflict(t *testing.T) {
	database := newTestStore(t)
	ctx := context.Background()
	asset, err := domain.NewDataAsset("并发资产", domain.ClassificationPublic, nil, "owner", time.Now())
	if err != nil {
		t.Fatalf("创建资产失败: %v", err)
	}
	if err := database.CreateAsset(ctx, *asset); err != nil {
		t.Fatalf("写入资产失败: %v", err)
	}
	// 首次以当前版本更新成功，数据库版本递增。
	if err := asset.MarkPurgeApproved(); err != nil {
		t.Fatalf("状态迁移失败: %v", err)
	}
	if err := database.UpdateAsset(ctx, *asset); err != nil {
		t.Fatalf("当前版本更新失败: %v", err)
	}
	// 用过期版本（仍为版本 1）再次更新应冲突。
	stale := *asset
	stale.Name = "已修改"
	if err := database.UpdateAsset(ctx, stale); err == nil {
		t.Fatal("再次使用过期版本应失败")
	}
}

func newTestStore(t *testing.T) *Store {
	t.Helper()
	database, err := Open(context.Background(), filepath.Join(t.TempDir(), "retentio.db"))
	if err != nil {
		t.Fatalf("打开测试数据库失败: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return database
}
