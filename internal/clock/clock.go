// Package clock 提供可注入的时间源，用于隔离真实时间，
// 使领域层与服务层的时间相关逻辑可以脱离真实墙钟进行确定性测试。
package clock

import "time"

// Clock 是可注入时钟的抽象。生产环境使用真实系统时钟，
// 测试环境使用固定或可手动推进的假时钟。
type Clock interface {
	// Now 返回当前时间。
	Now() time.Time
}

// RealClock 返回真实的系统时间。
type RealClock struct{}

// NewRealClock 创建一个真实时钟。
func NewRealClock() RealClock {
	return RealClock{}
}

// Now 返回 time.Now()。
func (RealClock) Now() time.Time {
	return time.Now()
}

// FixedClock 返回固定时间，主要用于测试与演示。
type FixedClock struct {
	t time.Time
}

// NewFixedClock 创建一个固定时钟。
func NewFixedClock(t time.Time) FixedClock {
	return FixedClock{t: t}
}

// Now 返回固定时间。
func (c FixedClock) Now() time.Time {
	return c.t
}
