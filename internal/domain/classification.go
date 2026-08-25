package domain

import (
	"fmt"
	"strings"
)

// Classification 表示数据资产的敏感度分类。敏感度从低到高排列，
// 用于留存策略与法定保留的选择器匹配。
type Classification string

const (
	ClassificationPublic       Classification = "public"
	ClassificationInternal     Classification = "internal"
	ClassificationConfidential Classification = "confidential"
	ClassificationRestricted   Classification = "restricted"
)

// classificationRank 保存每个分类的敏感度顺序值，值越大敏感度越高。
var classificationRank = map[Classification]int{
	ClassificationPublic:       1,
	ClassificationInternal:     2,
	ClassificationConfidential: 3,
	ClassificationRestricted:   4,
}

// ValidClassifications 返回所有合法分类，供文档与校验循环使用。
func ValidClassifications() []Classification {
	return []Classification{
		ClassificationPublic,
		ClassificationInternal,
		ClassificationConfidential,
		ClassificationRestricted,
	}
}

// IsValid 判断分类是否为合法枚举。
func (c Classification) IsValid() bool {
	_, ok := classificationRank[c]
	return ok
}

// Rank 返回分类的敏感度顺序值；非法分类返回 0。
func (c Classification) Rank() int {
	return classificationRank[c]
}

// ParseClassification 将字符串解析为分类。输入会被规范化（去除首尾空白并转小写），
// 非法输入返回校验错误。
func ParseClassification(raw string) (Classification, error) {
	normalized := Classification(strings.ToLower(strings.TrimSpace(raw)))
	if !normalized.IsValid() {
		return "", NewValidationError(fmt.Sprintf("非法数据分类: %q", raw))
	}
	return normalized, nil
}

// AtLeast 判断当前分类的敏感度是否不低于目标分类。
func (c Classification) AtLeast(other Classification) bool {
	return c.Rank() >= other.Rank()
}
