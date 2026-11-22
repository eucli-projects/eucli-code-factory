package domain

import (
	"encoding/hex"
	"encoding/json"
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
	KindInit          Kind = "init"           // 创建开发空间；对象为目标路径
	KindOpen          Kind = "open"           // 开分支；对象为分支名
	KindDataSeed      Kind = "data-seed"      // 开发期生成基线数据；对象为分支名
	KindInstanceStart Kind = "instance-start" // 开发期启动调试实例；对象为分支名
	KindInstanceStop  Kind = "instance-stop"  // 开发期停止调试实例；对象为分支名
	KindVerify        Kind = "verify"         // 自测；对象为分支名
	KindRetire        Kind = "retire"         // 退役分支；对象为分支名
	KindRound         Kind = "round"          // 合并队列执行一轮；对象为空，独占开发空间
)

// branchKinds 是作用于分支的作业类型，同一分支上这些作业互相冲突。
var branchKinds = map[Kind]bool{
	KindOpen: true, KindDataSeed: true, KindInstanceStart: true, KindInstanceStop: true,
	KindVerify: true, KindRetire: true,
}

// spaceKinds 是独占开发空间的作业类型，同一开发空间上这些作业互相冲突。
var spaceKinds = map[Kind]bool{KindRound: true}

func conflicts(a, b Kind) bool {
	return a == b || (branchKinds[a] && branchKinds[b]) || (spaceKinds[a] && spaceKinds[b])
}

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
	Reason   string          // 失败原因
	Result   json.RawMessage // 成功时的结果，内容由作业类型约定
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

// Succeed 把运行中的作业标记为成功，并记录结果。
func (j *Job) Succeed(now time.Time, result json.RawMessage) error {
	if j.State != StateRunning {
		return fmt.Errorf("作业 %s 处于 %s 状态，不能标记为成功", j.ID, j.State)
	}
	j.State, j.Result, j.Finished = StateSucceeded, result, now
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

// StateFilter 是列出作业时的状态筛选。
type StateFilter string

const (
	StateFilterActive StateFilter = "active" // 排队中与运行中
	StateFilterDone   StateFilter = "done"   // 已成功与已失败
	StateFilterAll    StateFilter = "all"
)

// Filter 是列出作业的条件。
type Filter struct {
	Space string      // 为空表示不限开发空间
	State StateFilter // 为空等同 StateFilterAll
	Limit int         // 最多返回条数，必须在 1～200 之间
}

// Validate 校验筛选条件。
func (f Filter) Validate() error {
	switch f.State {
	case "", StateFilterActive, StateFilterDone, StateFilterAll:
	default:
		return fmt.Errorf("作业状态筛选 %q 不合法：应为 active、done 或 all", f.State)
	}
	if f.Limit < 1 || f.Limit > 200 {
		return fmt.Errorf("作业条数 %d 不合法：应在 1～200 之间", f.Limit)
	}
	return nil
}

// Match 判断作业是否满足筛选条件（不考虑 Limit）。
func (f Filter) Match(j Job) bool {
	if f.Space != "" && j.Space != f.Space {
		return false
	}
	switch f.State {
	case StateFilterActive:
		return !j.Done()
	case StateFilterDone:
		return j.Done()
	default:
		return true
	}
}

// ConflictError 表示新作业与进行中的作业冲突。
type ConflictError struct {
	Active    Job  // 进行中、与新作业冲突的作业
	Candidate Kind // 新作业的类型
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("%s 作业 %s 正在%s，不能同时进行 %s 作业", e.Active.Kind, e.Active.ID, e.Active.scope(), e.Candidate)
}

// Admit 判断新作业能否接纳：同一开发空间、同一对象上互相冲突的作业，同时只能有一个。冲突时返回 *ConflictError。
func Admit(candidate Job, active []Job) error {
	for _, a := range active {
		if a.Done() {
			continue
		}
		if conflicts(a.Kind, candidate.Kind) && a.Space == candidate.Space && a.Target == candidate.Target {
			return &ConflictError{Active: a, Candidate: candidate.Kind}
		}
	}
	return nil
}

// scope 描述作业的作用范围：有对象时为对象，否则为开发空间。
func (j Job) scope() string {
	if j.Target != "" {
		return "处理 " + j.Target
	}
	return "开发空间 " + j.Space + " 中进行"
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
