package domain

import (
	"fmt"
	"time"
)

// RoundDelay 是自动调度的凑批时间，单位秒：需要开始一轮时先等待这么久，让陆续排队的分支进入同一轮（D12）。
type RoundDelay int

// Validate 校验凑批时间。
func (d RoundDelay) Validate() error {
	if d < 0 {
		return fmt.Errorf("凑批时间 %d 秒不合法：应不小于 0", int(d))
	}
	return nil
}

// Duration 返回凑批时间的时长。
func (d RoundDelay) Duration() time.Duration { return time.Duration(d) * time.Second }
