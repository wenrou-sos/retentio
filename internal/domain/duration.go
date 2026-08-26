package domain

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ParseRetentionDuration 将面向运维人员的留存时长字符串解析为 time.Duration。
// 支持以整数加单位的形式表达，单位包括 y（年，按 365 天计）、d（天）、
// h（小时）、m（分钟）、s（秒）。例如 "90d"、"7y"、"12h"。
func ParseRetentionDuration(raw string) (time.Duration, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return 0, NewValidationError("留存时长不能为空")
	}
	numberPart := value[:len(value)-1]
	unit := value[len(value)-1]
	count, err := strconv.Atoi(numberPart)
	if err != nil || count <= 0 {
		return 0, NewValidationError(fmt.Sprintf("非法留存时长: %q", raw))
	}
	switch unit {
	case 's':
		return time.Duration(count) * time.Second, nil
	case 'm':
		return time.Duration(count) * time.Minute, nil
	case 'h':
		return time.Duration(count) * time.Hour, nil
	case 'd':
		return time.Duration(count) * 24 * time.Hour, nil
	case 'y':
		return time.Duration(count) * 365 * 24 * time.Hour, nil
	default:
		return 0, NewValidationError(fmt.Sprintf("非法留存时长单位: %q", string(unit)))
	}
}
