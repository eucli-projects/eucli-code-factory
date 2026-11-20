package domain

import (
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// ID 是作业号。
type ID string

// IDBytes 是生成作业号所需的随机字节数。
const IDBytes = 6

// NewID 由随机字节生成作业号。随机字节由调用方提供，领域层不做 I/O。
func NewID(random [IDBytes]byte) ID {
	return ID("j-" + hex.EncodeToString(random[:]))
}

// Kind 是作业类型。
type Kind string

const (
	KindInit   Kind = "init"   // 创建开发空间；对象为目标路径
	KindVerify Kind = "verify" // 自测；对象为分支名
)

// State 是作业状态。
type State string

const (
	StateQueued    State = "queued"
	StateRunning   State = "running"
	StateSucceeded State = "succeeded"
	StateFailed    State = "failed"
)

// Job 是一次耗时操作。作业模块不依赖任何业务模块，开发空间与对象都以字符串记录。
type Job struct {
	ID       ID
	Kind     Kind
	Space    string // 开发空间 ID；不属于任何开发空间的作业为空
	Target   string // 作业对象，如分支名或目标路径
	State    State
	Reason   string // 失败原因
	Created  time.Time
	Started  time.Time
	Finished time.Time
}

// New 创建一个排队中的作业。
func New(id ID, kind Kind, space, target string, now time.Time) Job {
	return Job{ID: id, Kind: kind, Space: space, Target: target, State: StateQueued, Created: now}
}

// Start 把排队中的作业标记为运行中。
func (j *Job) Start(now time.Time) error {
	if j.State != StateQueued {
		return fmt.Errorf("作业 %s 处于 %s 状态，不能开始", j.ID, j.State)
	}
	j.State, j.Started = StateRunning, now
	return nil
}

// Succeed 把运行中的作业标记为成功。
func (j *Job) Succeed(now time.Time) error {
	if j.State != StateRunning {
		return fmt.Errorf("作业 %s 处于 %s 状态，不能标记为成功", j.ID, j.State)
	}
	j.State, j.Finished = StateSucceeded, now
	return nil
}

// Fail 把未结束的作业标记为失败，必须给出原因。
func (j *Job) Fail(now time.Time, reason string) error {
	if j.Done() {
		return fmt.Errorf("作业 %s 已结束，不能再标记为失败", j.ID)
	}
	if strings.TrimSpace(reason) == "" {
		return fmt.Errorf("作业 %s 标记为失败时必须给出原因", j.ID)
	}
	j.State, j.Reason, j.Finished = StateFailed, reason, now
	return nil
}

// Done 判断作业是否已结束。
func (j Job) Done() bool {
	return j.State == StateSucceeded || j.State == StateFailed
}

// Admit 判断新作业能否接纳：同一开发空间、同一对象上的同类作业，同时只能有一个。
func Admit(candidate Job, active []Job) error {
	for _, a := range active {
		if a.Done() {
			continue
		}
		if a.Kind == candidate.Kind && a.Space == candidate.Space && a.Target == candidate.Target {
			return fmt.Errorf("%s 作业 %s 正在处理 %s，同一对象上的同类作业同时只能有一个", a.Kind, a.ID, a.Target)
		}
	}
	return nil
}

// Limits 是服务器的作业限额。
type Limits struct {
	MaxBuilds int // 同时运行的构建数量上限
}

// Validate 校验作业限额。
func (l Limits) Validate() error {
	if l.MaxBuilds < 1 {
		return fmt.Errorf("同时构建上限 %d 不合法：应不小于 1", l.MaxBuilds)
	}
	return nil
}
