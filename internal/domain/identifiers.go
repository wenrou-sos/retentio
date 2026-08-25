package domain

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// ID 是领域实体使用的字符串标识。各实体使用不同的类型别名，
// 以便在编译期区分资产、策略、法定保留、清除任务与审计事件的标识。
type (
	AssetID      string
	PolicyID     string
	HoldID       string
	PurgeJobID   string
	AuditEventID string
)

// 各标识类型的前缀，用于在日志与错误信息中保持可读性。
const (
	assetPrefix      = "ast"
	policyPrefix     = "pol"
	holdPrefix       = "hld"
	purgeJobPrefix   = "prg"
	auditEventPrefix = "aud"
)

// newID 生成一个带有业务前缀的随机十六进制标识。
func newID(prefix string) string {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		// crypto/rand 在可用系统上几乎不会失败；若失败则退化为时间戳，
		// 保证调用方仍然能拿到可用的唯一标识。
		return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
	}
	return prefix + "_" + hex.EncodeToString(buf)
}

// NewAssetID 生成一个新的数据资产标识。
func NewAssetID() AssetID {
	return AssetID(newID(assetPrefix))
}

// NewPolicyID 生成一个新的留存策略标识。
func NewPolicyID() PolicyID {
	return PolicyID(newID(policyPrefix))
}

// NewHoldID 生成一个新的法定保留标识。
func NewHoldID() HoldID {
	return HoldID(newID(holdPrefix))
}

// NewPurgeJobID 生成一个新的清除任务标识。
func NewPurgeJobID() PurgeJobID {
	return PurgeJobID(newID(purgeJobPrefix))
}

// NewAuditEventID 生成一个新的审计事件标识。
func NewAuditEventID() AuditEventID {
	return AuditEventID(newID(auditEventPrefix))
}

// validIDPrefixes 返回标识前缀与对应说明的映射，用于校验解析后的标识。
func validIDPrefixes() map[string]string {
	return map[string]string{
		assetPrefix:      "asset",
		policyPrefix:     "policy",
		holdPrefix:       "legal_hold",
		purgeJobPrefix:   "purge_job",
		auditEventPrefix: "audit_event",
	}
}

// ValidateID 校验标识是否具有合法的“前缀_内容”结构。若前缀未知或内容为空，
// 返回描述性错误，帮助调用方快速定位无效输入。
func ValidateID(raw string, expectedPrefix string) error {
	if raw == "" {
		return NewValidationError("标识不能为空")
	}
	parts := strings.SplitN(raw, "_", 2)
	if len(parts) != 2 {
		return NewValidationError(fmt.Sprintf("标识格式非法: %s", raw))
	}
	if parts[1] == "" {
		return NewValidationError(fmt.Sprintf("标识内容为空: %s", raw))
	}
	if expectedPrefix != "" && parts[0] != expectedPrefix {
		return NewValidationError(fmt.Sprintf("标识前缀不匹配，期望 %s，实际 %s", expectedPrefix, parts[0]))
	}
	if _, ok := validIDPrefixes()[parts[0]]; !ok {
		return NewValidationError(fmt.Sprintf("未知标识前缀: %s", parts[0]))
	}
	return nil
}

// ParseAssetID 校验并返回数据资产标识。
func ParseAssetID(raw string) (AssetID, error) {
	if err := ValidateID(raw, assetPrefix); err != nil {
		return "", err
	}
	return AssetID(raw), nil
}

// ParsePolicyID 校验并返回留存策略标识。
func ParsePolicyID(raw string) (PolicyID, error) {
	if err := ValidateID(raw, policyPrefix); err != nil {
		return "", err
	}
	return PolicyID(raw), nil
}

// ParseHoldID 校验并返回法定保留标识。
func ParseHoldID(raw string) (HoldID, error) {
	if err := ValidateID(raw, holdPrefix); err != nil {
		return "", err
	}
	return HoldID(raw), nil
}

// ParsePurgeJobID 校验并返回清除任务标识。
func ParsePurgeJobID(raw string) (PurgeJobID, error) {
	if err := ValidateID(raw, purgeJobPrefix); err != nil {
		return "", err
	}
	return PurgeJobID(raw), nil
}
