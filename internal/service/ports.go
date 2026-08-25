// Package service 承载应用用例与编排逻辑，定义持久化端口并实现各业务服务。
package service

import (
	"context"
	"fmt"

	"retentio/internal/store"
)

// Transactor 抽象事务边界，允许服务在单个事务内编排多个仓库操作。
type Transactor interface {
	WithinTx(context.Context, func(store.Repository) error) error
}

// Dependencies 汇总服务层所需的端口依赖。
type Dependencies struct {
	Repository store.Repository
	Transactor Transactor
}

// validate 校验依赖是否完整，缺失时快速失败。
func (d Dependencies) validate() error {
	if d.Repository == nil {
		return fmt.Errorf("服务依赖缺少仓库实现")
	}
	if d.Transactor == nil {
		return fmt.Errorf("服务依赖缺少事务管理器")
	}
	return nil
}

// Page 表示分页请求。
type Page struct {
	Limit  int
	Offset int
}

// normalized 将分页参数归一化到合理范围。
func (p Page) normalized(maximum int) Page {
	if p.Limit <= 0 {
		p.Limit = 100
	}
	if p.Limit > maximum {
		p.Limit = maximum
	}
	if p.Offset < 0 {
		p.Offset = 0
	}
	return p
}
