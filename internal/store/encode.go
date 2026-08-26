package store

import (
	"encoding/json"

	"retentio/internal/domain"
)

// scanner 抽象 sql.Row 与 sql.Rows 的 Scan 方法，便于复用行扫描逻辑。
type scanner interface {
	Scan(dest ...any) error
}

// encodeTags 将标签集合编码为 JSON 数组字符串。
func encodeTags(tags []string) (string, error) {
	if tags == nil {
		tags = []string{}
	}
	data, err := json.Marshal(tags)
	if err != nil {
		return "", domain.NewInternalError("编码标签失败", err)
	}
	return string(data), nil
}

// decodeTags 将 JSON 数组字符串解码为标签集合。
func decodeTags(raw string) ([]string, error) {
	var tags []string
	if err := json.Unmarshal([]byte(raw), &tags); err != nil {
		return nil, domain.NewInternalError("解码标签失败", err)
	}
	if tags == nil {
		tags = []string{}
	}
	return tags, nil
}

// encodeDetails 将审计事件详情编码为 JSON 对象字符串。
func encodeDetails(details map[string]string) (string, error) {
	if details == nil {
		details = map[string]string{}
	}
	data, err := json.Marshal(details)
	if err != nil {
		return "", domain.NewInternalError("编码审计详情失败", err)
	}
	return string(data), nil
}

// decodeDetails 将 JSON 对象字符串解码为审计事件详情。
func decodeDetails(raw string) (map[string]string, error) {
	details := make(map[string]string)
	if err := json.Unmarshal([]byte(raw), &details); err != nil {
		return nil, domain.NewInternalError("解码审计详情失败", err)
	}
	return details, nil
}
