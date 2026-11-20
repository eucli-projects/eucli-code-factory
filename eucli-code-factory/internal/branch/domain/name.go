package domain

import (
	"fmt"
	"regexp"
	"strings"

	instance "eucli-code-factory/internal/instance/domain"
	space "eucli-code-factory/internal/space/domain"
)

var (
	taskPattern  = regexp.MustCompile(`^[0-9]{3}-[a-z0-9]+(-[a-z0-9]+)*$`)
	topicPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
)

// Name 是分支名：<任务>/<主题>，如 012-sync-engine/storage。
// 只能通过 ParseName 取得，零值不可用。比较请使用 String()。
type Name struct {
	task   string
	topic  string
	suffix instance.Suffix
	cell   space.Cell
}

// ParseName 校验分支名，并推导实例身份后缀与格子。
func ParseName(s string) (Name, error) {
	task, topic, ok := strings.Cut(s, "/")
	if !ok || strings.Contains(topic, "/") {
		return Name{}, fmt.Errorf("分支名 %q 不合法：格式应为 <任务>/<主题>，如 012-sync-engine/storage", s)
	}
	if !taskPattern.MatchString(task) {
		return Name{}, fmt.Errorf("分支名 %q 中的任务 %q 不合法：应为三位编号加任务名，如 012-sync-engine", s, task)
	}
	if !topicPattern.MatchString(topic) {
		return Name{}, fmt.Errorf("分支名 %q 中的主题 %q 不合法：应由小写字母、数字和单个连字符组成", s, topic)
	}
	suffix, err := instance.ParseSuffix(task[:3] + "-" + topic)
	if err != nil {
		return Name{}, fmt.Errorf("分支名 %q 推导出的实例身份后缀不合法：%w", s, err)
	}
	cell, err := space.TaskCell(task, topic)
	if err != nil {
		return Name{}, fmt.Errorf("分支名 %q 无法对应到格子：%w", s, err)
	}
	return Name{task: task, topic: topic, suffix: suffix, cell: cell}, nil
}

func (n Name) String() string { return n.task + "/" + n.topic }

// Task 返回任务名，如 012-sync-engine。
func (n Name) Task() string { return n.task }

// TaskNumber 返回任务编号，如 012。
func (n Name) TaskNumber() string { return n.task[:3] }

// Topic 返回主题，如 storage。
func (n Name) Topic() string { return n.topic }

// InstanceSuffix 返回实例身份后缀：<编号>-<主题>。
func (n Name) InstanceSuffix() instance.Suffix { return n.suffix }

// Cell 返回分支在工作树与运行区中的格子。
func (n Name) Cell() space.Cell { return n.cell }
