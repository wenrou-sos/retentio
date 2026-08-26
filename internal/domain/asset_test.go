package domain

import (
	"testing"
	"time"
)

func TestNewDataAssetNormalizesTagsAndValidates(t *testing.T) {
	now := time.Date(2026, 8, 25, 10, 0, 0, 0, time.UTC)
	asset, err := NewDataAsset("交易流水快照", ClassificationConfidential,
		[]string{" finance ", "finance", "regulatory"}, "数据平台组", now)
	if err != nil {
		t.Fatalf("创建资产失败: %v", err)
	}
	if len(asset.Tags) != 2 {
		t.Fatalf("标签去重后应为 2 个，实际 %d: %v", len(asset.Tags), asset.Tags)
	}
	if asset.Status != AssetStatusActive {
		t.Fatalf("初始状态应为 active，实际 %s", asset.Status)
	}
	if asset.Version != 1 {
		t.Fatalf("初始版本应为 1，实际 %d", asset.Version)
	}
}

func TestNewDataAssetRejectsInvalidFields(t *testing.T) {
	now := time.Now()
	if _, err := NewDataAsset("", ClassificationPublic, nil, "owner", now); err == nil {
		t.Fatal("空名称应被拒绝")
	}
	if _, err := NewDataAsset("name", Classification("secret"), nil, "owner", now); err == nil {
		t.Fatal("非法分类应被拒绝")
	}
	if _, err := NewDataAsset("name", ClassificationPublic, nil, "", now); err == nil {
		t.Fatal("空所有者应被拒绝")
	}
}

func TestAssetStateTransitions(t *testing.T) {
	now := time.Now()
	asset, err := NewDataAsset("资产", ClassificationInternal, nil, "owner", now)
	if err != nil {
		t.Fatalf("创建资产失败: %v", err)
	}
	if err := asset.MarkPurgeApproved(); err != nil {
		t.Fatalf("active -> purge_approved 应成功: %v", err)
	}
	if err := asset.MarkRetained(); err != nil {
		t.Fatalf("purge_approved -> retained 应成功: %v", err)
	}
	if err := asset.MarkActive(); err != nil {
		t.Fatalf("retained -> active 应成功: %v", err)
	}
	if err := asset.MarkPurgeApproved(); err != nil {
		t.Fatalf("active -> purge_approved 应成功: %v", err)
	}
	if err := asset.MarkPurged(); err != nil {
		t.Fatalf("purge_approved -> purged 应成功: %v", err)
	}
	if err := asset.MarkActive(); err == nil {
		t.Fatal("purged -> active 应被拒绝")
	}
}

func TestMarkPurgedRequiresApproval(t *testing.T) {
	now := time.Now()
	asset, err := NewDataAsset("资产", ClassificationPublic, nil, "owner", now)
	if err != nil {
		t.Fatalf("创建资产失败: %v", err)
	}
	if err := asset.MarkPurged(); err == nil {
		t.Fatal("active 状态直接清除应被拒绝")
	}
}
