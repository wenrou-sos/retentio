package service

import (
	"context"
	"strings"

	"retentio/internal/clock"
	"retentio/internal/domain"
	"retentio/internal/store"
)

// AssetService 负责数据资产的登记、查询与修改。
type AssetService struct {
	repo  store.Repository
	tx    Transactor
	clock clock.Clock
}

// CreateAssetInput 是登记资产的输入。
type CreateAssetInput struct {
	Name           string
	Classification domain.Classification
	Tags           []string
	Owner          string
	Actor          string
}

// UpdateAssetInput 是修改资产的输入。
type UpdateAssetInput struct {
	Name           string
	Classification domain.Classification
	Tags           []string
	Owner          string
	Actor          string
}

// NewAssetService 构造资产服务。
func NewAssetService(deps Dependencies, wallClock clock.Clock) (*AssetService, error) {
	if err := deps.validate(); err != nil {
		return nil, err
	}
	return &AssetService{repo: deps.Repository, tx: deps.Transactor, clock: wallClock}, nil
}

// Create 登记一条新的数据资产，并写入审计事件。
func (s *AssetService) Create(ctx context.Context, input CreateAssetInput) (domain.DataAsset, error) {
	now := s.clock.Now()
	asset, err := domain.NewDataAsset(strings.TrimSpace(input.Name), input.Classification,
		input.Tags, strings.TrimSpace(input.Owner), now)
	if err != nil {
		return domain.DataAsset{}, err
	}
	err = s.tx.WithinTx(ctx, func(repo store.Repository) error {
		if err := repo.CreateAsset(ctx, *asset); err != nil {
			return err
		}
		_ = repo.AppendAudit(ctx, *domain.NewAuditEvent(domain.ActionAssetCreated, input.Actor,
			"asset", string(asset.ID), map[string]string{
				"name":           asset.Name,
				"classification": string(asset.Classification),
			}, now))
		return nil
	})
	if err != nil {
		return domain.DataAsset{}, err
	}
	return *asset, nil
}

// Get 按标识查询资产。
func (s *AssetService) Get(ctx context.Context, id domain.AssetID) (domain.DataAsset, error) {
	return s.repo.GetAsset(ctx, id)
}

// List 分页查询资产。
func (s *AssetService) List(ctx context.Context, filter store.AssetFilter, page Page) ([]domain.DataAsset, error) {
	page = page.normalized(500)
	filter.Limit = page.Limit
	filter.Offset = page.Offset
	return s.repo.ListAssets(ctx, filter)
}

// Update 修改资产的可变字段，使用乐观版本号检测并发冲突。
func (s *AssetService) Update(ctx context.Context, id domain.AssetID, input UpdateAssetInput) (domain.DataAsset, error) {
	now := s.clock.Now()
	var updated domain.DataAsset
	err := s.tx.WithinTx(ctx, func(repo store.Repository) error {
		asset, err := repo.GetAsset(ctx, id)
		if err != nil {
			return err
		}
		if err := asset.Update(strings.TrimSpace(input.Name), input.Classification,
			input.Tags, strings.TrimSpace(input.Owner)); err != nil {
			return err
		}
		if err := repo.UpdateAsset(ctx, asset); err != nil {
			return err
		}
		if err := repo.AppendAudit(ctx, *domain.NewAuditEvent(domain.ActionAssetUpdated, input.Actor,
			"asset", string(id), map[string]string{
				"name":           asset.Name,
				"classification": string(asset.Classification),
			}, now)); err != nil {
			return err
		}
		updated = asset
		return nil
	})
	if err != nil {
		return domain.DataAsset{}, err
	}
	return updated, nil
}
