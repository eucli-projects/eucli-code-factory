package domain

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	space "eucli-code-factory/internal/space/domain"
)

// 固定槽位：main 与 integration 各占一个，分支从 2 号起分配。
const (
	MainSlot        = 0
	IntegrationSlot = 1
	FirstBranchSlot = 2
)

// VerifyResult 是自测结果。
type VerifyResult string

const (
	VerifyPassed VerifyResult = "passed"
	VerifyFailed VerifyResult = "failed"
)

// VerifyRecord 是一次自测的记录。
type VerifyRecord struct {
	Commit string
	Result VerifyResult
	Reason string // 失败原因；通过时为空
	Time   time.Time
}

var commitPattern = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

// ValidateCommit 校验提交号：必须是完整的 40 位（SHA-1）或 64 位（SHA-256）小写十六进制。
func ValidateCommit(commit string) error {
	if !commitPattern.MatchString(commit) {
		return fmt.Errorf("提交号 %q 不合法：应为完整的 40 位或 64 位十六进制", commit)
	}
	return nil
}

func (r VerifyRecord) validate() error {
	if err := ValidateCommit(r.Commit); err != nil {
		return err
	}
	switch r.Result {
	case VerifyPassed:
		if r.Reason != "" {
			return fmt.Errorf("通过的自测记录不应带失败原因")
		}
	case VerifyFailed:
		if strings.TrimSpace(r.Reason) == "" {
			return fmt.Errorf("失败的自测记录必须带失败原因")
		}
	default:
		return fmt.Errorf("自测结果 %q 不合法", r.Result)
	}
	if r.Time.IsZero() {
		return fmt.Errorf("自测记录缺少时间")
	}
	return nil
}

// Entry 是登记表中的一个分支。
type Entry struct {
	Name Name
	Slot int
}

func (e Entry) String() string { return fmt.Sprintf("%s（槽位 %d）", e.Name, e.Slot) }

// Registry 是开发空间的登记表：分支、槽位与自测记录。
type Registry struct {
	ports    *space.PortConfig // 槽位分配所依据的端口参数；没有分支时为空
	branches map[string]*branchState
}

type branchState struct {
	entry        Entry
	verifies     []VerifyRecord
	debugRunning bool
}

// NewRegistry 返回空登记表。
func NewRegistry() *Registry {
	return &Registry{branches: map[string]*branchState{}}
}

// Open 登记一个新分支并分配槽位。
func (r *Registry) Open(name Name, ports space.PortConfig) (Entry, error) {
	if err := r.CheckPorts(ports); err != nil {
		return Entry{}, err
	}
	key := name.String()
	if _, ok := r.branches[key]; ok {
		return Entry{}, fmt.Errorf("分支 %s 已登记", key)
	}
	for _, b := range r.branches {
		if b.entry.Name.InstanceSuffix() == name.InstanceSuffix() {
			return Entry{}, fmt.Errorf("分支 %s 的实例身份后缀 %s 与已登记的分支 %s 冲突", key, name.InstanceSuffix(), b.entry.Name)
		}
	}
	slot, ok := r.freeSlot(ports.Slots)
	if !ok {
		return Entry{}, &SlotsExhaustedError{Slots: ports.Slots, Occupants: r.Entries()}
	}
	entry := Entry{Name: name, Slot: slot}
	r.branches[key] = &branchState{entry: entry}
	if r.ports == nil {
		p := ports
		r.ports = &p
	}
	return entry, nil
}

func (r *Registry) freeSlot(slots int) (int, bool) {
	used := map[int]bool{}
	for _, b := range r.branches {
		used[b.entry.Slot] = true
	}
	for s := FirstBranchSlot; s < slots; s++ {
		if !used[s] {
			return s, true
		}
	}
	return 0, false
}

// Retire 注销分支并释放槽位。
func (r *Registry) Retire(name Name) error {
	key := name.String()
	if _, ok := r.branches[key]; !ok {
		return fmt.Errorf("分支 %s 未登记", key)
	}
	delete(r.branches, key)
	if len(r.branches) == 0 {
		r.ports = nil
	}
	return nil
}

// Entry 查询已登记的分支。
func (r *Registry) Entry(name Name) (Entry, bool) {
	b, ok := r.branches[name.String()]
	if !ok {
		return Entry{}, false
	}
	return b.entry, true
}

// Entries 返回全部已登记的分支，按槽位排列。
func (r *Registry) Entries() []Entry {
	out := make([]Entry, 0, len(r.branches))
	for _, b := range r.branches {
		out = append(out, b.entry)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slot < out[j].Slot })
	return out
}

// CheckPorts 检查端口参数与已分配的槽位是否一致：
// 仍有分支占用槽位时，base 与 step 不能改变，slots 不能小于已占用的槽位。
func (r *Registry) CheckPorts(ports space.PortConfig) error {
	if r.ports == nil {
		return nil
	}
	occupants := r.Entries()
	if ports.Base != r.ports.Base || ports.Step != r.ports.Step {
		return &PortsChangedError{InEffect: *r.ports, Configured: ports, Occupants: occupants}
	}
	if top := occupants[len(occupants)-1].Slot; ports.Slots <= top {
		return &PortsChangedError{InEffect: *r.ports, Configured: ports, Occupants: occupants}
	}
	return nil
}

// RecordVerify 写入一条自测记录。
func (r *Registry) RecordVerify(name Name, rec VerifyRecord) error {
	b, ok := r.branches[name.String()]
	if !ok {
		return fmt.Errorf("分支 %s 未登记", name)
	}
	if err := rec.validate(); err != nil {
		return fmt.Errorf("分支 %s 的自测记录不合法：%w", name, err)
	}
	b.verifies = append(b.verifies, rec)
	return nil
}

// Verifications 返回分支的全部自测记录，按写入顺序排列。
func (r *Registry) Verifications(name Name) ([]VerifyRecord, error) {
	b, ok := r.branches[name.String()]
	if !ok {
		return nil, fmt.Errorf("分支 %s 未登记", name)
	}
	return append([]VerifyRecord(nil), b.verifies...), nil
}

// DebugRunning 返回分支当前是否登记了运行中的调试实例。
func (r *Registry) DebugRunning(name Name) bool {
	b, ok := r.branches[name.String()]
	return ok && b.debugRunning
}

// SetDebugRunning 记录分支的调试实例运行状态。
func (r *Registry) SetDebugRunning(name Name, running bool) error {
	b, ok := r.branches[name.String()]
	if !ok {
		return fmt.Errorf("分支 %s 未登记", name)
	}
	b.debugRunning = running
	return nil
}

// CheckQueueable 检查分支能否排队：当前提交必须有自测通过的记录。
func (r *Registry) CheckQueueable(name Name, head string) error {
	b, ok := r.branches[name.String()]
	if !ok {
		return fmt.Errorf("分支 %s 未登记", name)
	}
	lastPassed := ""
	for _, v := range b.verifies {
		if v.Result != VerifyPassed {
			continue
		}
		if v.Commit == head {
			return nil
		}
		lastPassed = v.Commit
	}
	msg := fmt.Sprintf("分支 %s 的当前提交 %s 没有自测通过记录", name, short(head))
	if lastPassed != "" {
		msg += fmt.Sprintf("，最近一次通过的是 %s", short(lastPassed))
	}
	return fmt.Errorf("%s", msg)
}

func short(commit string) string {
	if len(commit) > 7 {
		return commit[:7]
	}
	return commit
}

// SlotsExhaustedError 表示槽位已用完。
type SlotsExhaustedError struct {
	Slots     int
	Occupants []Entry
}

func (e *SlotsExhaustedError) Error() string {
	return fmt.Sprintf("槽位已用完：共 %d 个，main 与 integration 占 2 个；占用槽位的分支：%s",
		e.Slots, joinEntries(e.Occupants))
}

// PortsChangedError 表示端口参数与登记表中的槽位分配矛盾。
type PortsChangedError struct {
	InEffect   space.PortConfig
	Configured space.PortConfig
	Occupants  []Entry
}

func (e *PortsChangedError) Error() string {
	return fmt.Sprintf("端口参数与登记表不一致：登记表按 base=%d、step=%d 分配槽位，配置为 base=%d、step=%d、slots=%d；"+
		"仍占用槽位的分支：%s。请先退役这些分支，或把配置改回原值",
		e.InEffect.Base, e.InEffect.Step, e.Configured.Base, e.Configured.Step, e.Configured.Slots, joinEntries(e.Occupants))
}

func joinEntries(entries []Entry) string {
	parts := make([]string, len(entries))
	for i, e := range entries {
		parts[i] = e.String()
	}
	return strings.Join(parts, "、")
}

// RegistryState 是登记表的持久化形态，由基础设施层读写。
type RegistryState struct {
	Ports    *space.PortConfig
	Branches []BranchState
}

// BranchState 是登记表中一个分支的持久化形态。
type BranchState struct {
	Name         string
	Slot         int
	Verifies     []VerifyRecord
	DebugRunning bool
}

// State 导出登记表的持久化形态，分支按槽位排列。
func (r *Registry) State() RegistryState {
	s := RegistryState{}
	if r.ports != nil {
		p := *r.ports
		s.Ports = &p
	}
	for _, e := range r.Entries() {
		b := r.branches[e.Name.String()]
		s.Branches = append(s.Branches, BranchState{
			Name:         e.Name.String(),
			Slot:         e.Slot,
			Verifies:     append([]VerifyRecord(nil), b.verifies...),
			DebugRunning: b.debugRunning,
		})
	}
	return s
}

// RestoreRegistry 从持久化形态恢复登记表，并校验其中的全部约束。
func RestoreRegistry(s RegistryState) (*Registry, error) {
	r := NewRegistry()
	if (s.Ports == nil) != (len(s.Branches) == 0) {
		return nil, fmt.Errorf("登记表损坏：端口参数应当在且仅在有分支时存在")
	}
	if s.Ports != nil {
		p := *s.Ports
		r.ports = &p
	}
	slots := map[int]string{}
	suffixes := map[string]string{}
	for _, bs := range s.Branches {
		name, err := ParseName(bs.Name)
		if err != nil {
			return nil, fmt.Errorf("登记表损坏：%w", err)
		}
		if _, dup := r.branches[bs.Name]; dup {
			return nil, fmt.Errorf("登记表损坏：分支 %s 重复登记", bs.Name)
		}
		if bs.Slot < FirstBranchSlot || bs.Slot >= s.Ports.Slots {
			return nil, fmt.Errorf("登记表损坏：分支 %s 的槽位 %d 超出范围", bs.Name, bs.Slot)
		}
		if other, dup := slots[bs.Slot]; dup {
			return nil, fmt.Errorf("登记表损坏：槽位 %d 同时分配给 %s 与 %s", bs.Slot, other, bs.Name)
		}
		suffix := name.InstanceSuffix().String()
		if other, dup := suffixes[suffix]; dup {
			return nil, fmt.Errorf("登记表损坏：%s 与 %s 的实例身份后缀都是 %s", other, bs.Name, suffix)
		}
		for _, v := range bs.Verifies {
			if err := v.validate(); err != nil {
				return nil, fmt.Errorf("登记表损坏：分支 %s 的自测记录不合法：%w", bs.Name, err)
			}
		}
		slots[bs.Slot] = bs.Name
		suffixes[suffix] = bs.Name
		r.branches[bs.Name] = &branchState{
			entry:        Entry{Name: name, Slot: bs.Slot},
			verifies:     append([]VerifyRecord(nil), bs.Verifies...),
			debugRunning: bs.DebugRunning,
		}
	}
	return r, nil
}
