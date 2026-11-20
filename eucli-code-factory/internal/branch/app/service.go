// Package app 实现分支的用例：开分支、自测、排队检查、退役、取得执行环境、查看状态。
package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	adapter "eucli-code-factory/internal/adapter/domain"
	branch "eucli-code-factory/internal/branch/domain"
	instanceapp "eucli-code-factory/internal/instance/app"
	instance "eucli-code-factory/internal/instance/domain"
	spaceapp "eucli-code-factory/internal/space/app"
	space "eucli-code-factory/internal/space/domain"
)

// Git 是分支用例所需的 git 能力。
type Git interface {
	CurrentBranch(ctx context.Context, dir string) (string, error)
	Head(ctx context.Context, dir string) (string, error)
	Changes(ctx context.Context, dir string) ([]string, error)
	IgnoredPaths(ctx context.Context, dir string) ([]string, error)
	BranchExists(ctx context.Context, repo, branch string) (bool, error)
	AddWorktree(ctx context.Context, repo, path, branch, startPoint string) error
	RemoveWorktree(ctx context.Context, repo, path string) error
	PruneWorktrees(ctx context.Context, repo string) error
	DeleteBranch(ctx context.Context, repo, branch string) error
	WorktreeBranches(ctx context.Context, repo string) (map[string]string, error)
}

// Spaces 打开开发空间，并串行化修改登记表的操作。
type Spaces interface {
	Open(id space.ID) (spaceapp.Space, error)
	Serialize(id space.ID, fn func() error) error
}

// Registries 读写登记表。
type Registries interface {
	LoadRegistry(root string) (*branch.Registry, error)
	SaveRegistry(root string, r *branch.Registry) error
}

// Adapter 读取适配器清单并执行适配器命令。
type Adapter interface {
	instanceapp.Adapter
	LoadManifest(worktree string) (adapter.Manifest, error)
}

// Dirs 操作目录。
type Dirs interface {
	Ensure(paths ...string) error
	Remove(path string) error
	RemoveIfEmpty(path string) error
	Exists(path string) (bool, error)
}

// Tester 执行实例测试。
type Tester interface {
	Run(ctx context.Context, m adapter.Manifest, c adapter.Context) error
}

// RetireGuard 检查分支能否手动退役，例如参加集成轮的分支不能手动退役。
// 在开发空间的串行化内调用，实现不得再次进入串行化。
type RetireGuard interface {
	CheckRetire(ctx context.Context, id space.ID, name branch.Name) error
}

// Deps 汇集分支用例依赖的外部能力。
type Deps struct {
	Spaces      Spaces
	Registries  Registries
	Git         Git
	Adapter     Adapter
	Tester      Tester
	Dirs        Dirs
	RetireGuard RetireGuard
	Now         func() time.Time
	DepsTimeout time.Duration
}

// Service 实现分支用例。
type Service struct {
	d Deps
}

// New 创建分支服务。
func New(d Deps) *Service { return &Service{d: d} }

// RegistryInitializer 在创建开发空间时写入空登记表。
type RegistryInitializer struct {
	Registries Registries
}

// InitSpace 为新建的开发空间写入空登记表。
func (r RegistryInitializer) InitSpace(_ context.Context, sp spaceapp.Space) error {
	return r.Registries.SaveRegistry(sp.Layout.Root(), branch.NewRegistry())
}

// Opened 是开分支的结果。
type Opened struct {
	Branch     string `json:"branch"`
	Slot       int    `json:"slot"`
	Suffix     string `json:"suffix"`
	PortBase   int    `json:"portBase"`
	Worktree   string `json:"worktree"`
	DepsStatus string `json:"depsStatus"` // ok、not-applicable 或 failed
	DepsReason string `json:"depsReason,omitempty"`
}

// Open 从 main 开出分支：登记并分配槽位、创建工作树与运行区，然后准备依赖。
// 依赖准备失败不撤销分支：适配器可能需要在这个分支上修复；结果中如实报告失败原因。
func (s *Service) Open(ctx context.Context, id space.ID, raw string) (Opened, error) {
	name, err := branch.ParseName(raw)
	if err != nil {
		return Opened{}, err
	}
	sp, err := s.d.Spaces.Open(id)
	if err != nil {
		return Opened{}, err
	}
	root, repo := sp.Layout.Root(), sp.Layout.SourceRepo()
	wt := sp.Layout.Worktree(name.Cell())
	rt := sp.Layout.Runtime(name.Cell())

	var entry branch.Entry
	err = s.d.Spaces.Serialize(id, func() error {
		reg, err := s.d.Registries.LoadRegistry(root)
		if err != nil {
			return err
		}
		if err := s.checkConsistency(ctx, sp, reg); err != nil {
			return err
		}
		if entry, err = reg.Open(name, sp.Config.Ports); err != nil {
			return err
		}
		if exists, err := s.d.Git.BranchExists(ctx, repo, name.String()); err != nil {
			return err
		} else if exists {
			return fmt.Errorf("git 中已有分支 %s，但登记表中没有它；请先处理这个分支", name)
		}
		if err := s.d.Git.AddWorktree(ctx, repo, wt, name.String(), sp.Config.MainBranch); err != nil {
			return err
		}
		if err := s.d.Dirs.Ensure(rt.Build, rt.Instance, rt.Deps, rt.QuickBuild, rt.Tools); err != nil {
			return errors.Join(err, s.undoWorktree(ctx, repo, wt, name))
		}
		if err := s.d.Registries.SaveRegistry(root, reg); err != nil {
			return errors.Join(err, s.undoWorktree(ctx, repo, wt, name))
		}
		return nil
	})
	if err != nil {
		return Opened{}, err
	}

	base, _ := instance.PortsFor(sp.Config.Ports, entry.Slot, 0)
	opened := Opened{Branch: name.String(), Slot: entry.Slot, Suffix: name.InstanceSuffix().String(),
		PortBase: base.Base, Worktree: wt}
	out, err := s.prepareDeps(ctx, sp, entry, wt)
	if err != nil {
		opened.DepsStatus, opened.DepsReason = string(adapter.StatusFailed), err.Error()
		return opened, nil
	}
	opened.DepsStatus, opened.DepsReason = string(out.Status), out.Reason
	return opened, nil
}

func (s *Service) undoWorktree(ctx context.Context, repo, wt string, name branch.Name) error {
	return errors.Join(s.d.Git.RemoveWorktree(ctx, repo, wt), s.d.Git.DeleteBranch(ctx, repo, name.String()))
}

func (s *Service) prepareDeps(ctx context.Context, sp spaceapp.Space, entry branch.Entry, wt string) (adapter.Outcome, error) {
	m, err := s.d.Adapter.LoadManifest(wt)
	if err != nil {
		return adapter.Outcome{}, err
	}
	c, err := s.context(sp, entry, m)
	if err != nil {
		return adapter.Outcome{}, err
	}
	logPath := filepath.Join(c.Runtime.Tools, "open", "deps.log")
	return s.d.Adapter.Run(ctx, m, adapter.CmdDeps, c, s.d.DepsTimeout, logPath)
}

// context 组装注入给适配器命令的信息。
func (s *Service) context(sp spaceapp.Space, entry branch.Entry, m adapter.Manifest) (adapter.Context, error) {
	ports, err := instance.PortsFor(sp.Config.Ports, entry.Slot, m.Ports)
	if err != nil {
		return adapter.Context{}, err
	}
	return adapter.Context{
		Worktree:  sp.Layout.Worktree(entry.Name.Cell()),
		Runtime:   sp.Layout.Runtime(entry.Name.Cell()),
		DepsStore: sp.Layout.Shared().Deps,
		Suffix:    entry.Name.InstanceSuffix().String(),
		PortBase:  ports.Base,
		PortCount: ports.Count,
	}, nil
}

// Verified 是一次通过的自测。
type Verified struct {
	Branch string `json:"branch"`
	Commit string `json:"commit"`
}

// Verify 对分支当前提交执行自测，并把结果写入登记表。
// 工作树有未提交的改动或不在登记的分支上时拒绝自测，不写记录。
func (s *Service) Verify(ctx context.Context, id space.ID, raw string) (Verified, error) {
	name, err := branch.ParseName(raw)
	if err != nil {
		return Verified{}, err
	}
	sp, err := s.d.Spaces.Open(id)
	if err != nil {
		return Verified{}, err
	}
	reg, err := s.d.Registries.LoadRegistry(sp.Layout.Root())
	if err != nil {
		return Verified{}, err
	}
	entry, ok := reg.Entry(name)
	if !ok {
		return Verified{}, fmt.Errorf("分支 %s 未登记", name)
	}
	wt := sp.Layout.Worktree(name.Cell())
	head, err := s.snapshot(ctx, wt, name)
	if err != nil {
		return Verified{}, fmt.Errorf("拒绝自测：%w", err)
	}

	verr := s.runVerify(ctx, sp, entry, wt)

	// 自测期间工作树必须保持不变，否则测试的内容与提交对不上。
	after, err := s.snapshot(ctx, wt, name)
	if err != nil {
		return Verified{}, errors.Join(verr, fmt.Errorf("自测期间工作树发生了变化，本次结果作废：%w", err))
	}
	if after != head {
		return Verified{}, errors.Join(verr, fmt.Errorf("自测期间提交从 %s 变为 %s，本次结果作废", head, after))
	}

	rec := branch.VerifyRecord{Commit: head, Result: branch.VerifyPassed, Time: s.d.Now()}
	if verr != nil {
		rec.Result, rec.Reason = branch.VerifyFailed, verr.Error()
	}
	err = s.d.Spaces.Serialize(id, func() error {
		reg, err := s.d.Registries.LoadRegistry(sp.Layout.Root())
		if err != nil {
			return err
		}
		if err := reg.RecordVerify(name, rec); err != nil {
			return err
		}
		return s.d.Registries.SaveRegistry(sp.Layout.Root(), reg)
	})
	if err != nil {
		return Verified{}, errors.Join(verr, fmt.Errorf("写入自测记录失败：%w", err))
	}
	if verr != nil {
		return Verified{}, verr
	}
	return Verified{Branch: name.String(), Commit: head}, nil
}

// snapshot 检查工作树在登记的分支上且没有未提交的改动，返回当前提交号。
func (s *Service) snapshot(ctx context.Context, wt string, name branch.Name) (string, error) {
	current, err := s.d.Git.CurrentBranch(ctx, wt)
	if err != nil {
		return "", err
	}
	if current != name.String() {
		return "", fmt.Errorf("工作树 %s 应在分支 %s 上，实际在 %s", wt, name, current)
	}
	changes, err := s.d.Git.Changes(ctx, wt)
	if err != nil {
		return "", err
	}
	if len(changes) > 0 {
		return "", fmt.Errorf("工作树有未提交的改动：%s；测试与排队的内容必须与某个提交完全一致，请先提交或丢弃这些改动",
			summarize(changes))
	}
	return s.d.Git.Head(ctx, wt)
}

func (s *Service) runVerify(ctx context.Context, sp spaceapp.Space, entry branch.Entry, wt string) error {
	m, err := s.d.Adapter.LoadManifest(wt)
	if err != nil {
		return err
	}
	if err := s.checkExceptions(ctx, wt, m); err != nil {
		return err
	}
	c, err := s.context(sp, entry, m)
	if err != nil {
		return err
	}
	if err := s.d.Tester.Run(ctx, m, c); err != nil {
		return fmt.Errorf("%w（日志：%s）", err, instanceapp.LogDir(c))
	}
	// 构建与测试不得在工作树中留下未登记的产物。
	return s.checkExceptions(ctx, wt, m)
}

func (s *Service) checkExceptions(ctx context.Context, wt string, m adapter.Manifest) error {
	ignored, err := s.d.Git.IgnoredPaths(ctx, wt)
	if err != nil {
		return err
	}
	if unregistered := adapter.Unregistered(ignored, m.Exceptions); len(unregistered) > 0 {
		return fmt.Errorf("工作树中有未登记的例外：%s；请登记到 .dev-tools/adapter.toml 的 [[exceptions]]，或移出工作树",
			summarize(unregistered))
	}
	return nil
}

func summarize(items []string) string {
	const limit = 10
	if len(items) <= limit {
		return strings.Join(items, "、")
	}
	return strings.Join(items[:limit], "、") + fmt.Sprintf(" 等 %d 项", len(items))
}

// CheckQueueable 检查分支能否排队，返回可排队的提交号。依次检查：分支已登记；工作树在该分支上且没有未提交的改动；
// 工作树中没有未登记的例外；当前提交有自测通过记录。只读取，不修改登记表。
func (s *Service) CheckQueueable(ctx context.Context, id space.ID, raw string) (string, error) {
	name, err := branch.ParseName(raw)
	if err != nil {
		return "", err
	}
	sp, err := s.d.Spaces.Open(id)
	if err != nil {
		return "", err
	}
	reg, err := s.d.Registries.LoadRegistry(sp.Layout.Root())
	if err != nil {
		return "", err
	}
	if _, ok := reg.Entry(name); !ok {
		return "", fmt.Errorf("分支 %s 未登记", name)
	}
	wt := sp.Layout.Worktree(name.Cell())
	head, err := s.snapshot(ctx, wt, name)
	if err != nil {
		return "", err
	}
	m, err := s.d.Adapter.LoadManifest(wt)
	if err != nil {
		return "", err
	}
	if err := s.checkExceptions(ctx, wt, m); err != nil {
		return "", err
	}
	if err := reg.CheckQueueable(name, head); err != nil {
		return "", fmt.Errorf("%w；请先自测通过后再排队", err)
	}
	return head, nil
}

// Retire 手动退役分支：先经 RetireGuard 检查，再删除工作树、分支与运行区，释放槽位。工作树已不存在时照常完成退役。
func (s *Service) Retire(ctx context.Context, id space.ID, raw string) error {
	return s.retire(ctx, id, raw, func(name branch.Name) error {
		return s.d.RetireGuard.CheckRetire(ctx, id, name)
	})
}

// RetireMerged 退役已进入 main 的分支，供合并队列在一轮中调用：流程与 Retire 相同，不做手动退役检查。
func (s *Service) RetireMerged(ctx context.Context, id space.ID, raw string) error {
	return s.retire(ctx, id, raw, func(branch.Name) error { return nil })
}

// retire 在开发空间串行化内退役分支；check 在确认分支已登记后、动手前调用，返回错误时不做任何改动。
func (s *Service) retire(ctx context.Context, id space.ID, raw string, check func(branch.Name) error) error {
	name, err := branch.ParseName(raw)
	if err != nil {
		return err
	}
	sp, err := s.d.Spaces.Open(id)
	if err != nil {
		return err
	}
	root, repo := sp.Layout.Root(), sp.Layout.SourceRepo()
	wt := sp.Layout.Worktree(name.Cell())
	rt := sp.Layout.Runtime(name.Cell())
	return s.d.Spaces.Serialize(id, func() error {
		reg, err := s.d.Registries.LoadRegistry(root)
		if err != nil {
			return err
		}
		if _, ok := reg.Entry(name); !ok {
			return fmt.Errorf("分支 %s 未登记", name)
		}
		if err := check(name); err != nil {
			return err
		}
		if exists, err := s.d.Dirs.Exists(wt); err != nil {
			return err
		} else if exists {
			if err := s.d.Git.RemoveWorktree(ctx, repo, wt); err != nil {
				return err
			}
		} else if err := s.d.Git.PruneWorktrees(ctx, repo); err != nil {
			return err
		}
		if exists, err := s.d.Git.BranchExists(ctx, repo, name.String()); err != nil {
			return err
		} else if exists {
			if err := s.d.Git.DeleteBranch(ctx, repo, name.String()); err != nil {
				return err
			}
		}
		if err := s.d.Dirs.Remove(rt.Root); err != nil {
			return err
		}
		if err := reg.Retire(name); err != nil {
			return err
		}
		if err := s.d.Registries.SaveRegistry(root, reg); err != nil {
			return err
		}
		return errors.Join(s.d.Dirs.RemoveIfEmpty(filepath.Dir(wt)), s.d.Dirs.RemoveIfEmpty(filepath.Dir(rt.Root)))
	})
}

// Env 返回在分支上执行本地命令（如快速构建）所用的环境变量。
func (s *Service) Env(ctx context.Context, id space.ID, raw string) ([]string, error) {
	name, err := branch.ParseName(raw)
	if err != nil {
		return nil, err
	}
	sp, err := s.d.Spaces.Open(id)
	if err != nil {
		return nil, err
	}
	reg, err := s.d.Registries.LoadRegistry(sp.Layout.Root())
	if err != nil {
		return nil, err
	}
	entry, ok := reg.Entry(name)
	if !ok {
		return nil, fmt.Errorf("分支 %s 未登记", name)
	}
	m, err := s.d.Adapter.LoadManifest(sp.Layout.Worktree(name.Cell()))
	if err != nil {
		return nil, err
	}
	c, err := s.context(sp, entry, m)
	if err != nil {
		return nil, err
	}
	return m.ExecEnv(c), nil
}

// VerifyInfo 是一条自测记录。
type VerifyInfo struct {
	Commit string    `json:"commit"`
	Result string    `json:"result"`
	Reason string    `json:"reason,omitempty"`
	Time   time.Time `json:"time"`
}

// BranchStatus 是一个分支的状态。
type BranchStatus struct {
	Name       string      `json:"name"`
	Slot       int         `json:"slot"`
	Suffix     string      `json:"suffix"`
	PortBase   int         `json:"portBase"`
	Worktree   string      `json:"worktree"`
	LastVerify *VerifyInfo `json:"lastVerify,omitempty"`
}

// Status 是开发空间的状态。
type Status struct {
	ID         string         `json:"id"`
	Root       string         `json:"root"`
	MainBranch string         `json:"mainBranch"`
	Branches   []BranchStatus `json:"branches"`
	Problems   []string       `json:"problems"`
}

// Status 返回开发空间的状态，包括一致性检查发现的问题。
func (s *Service) Status(ctx context.Context, id space.ID) (Status, error) {
	sp, err := s.d.Spaces.Open(id)
	if err != nil {
		return Status{}, err
	}
	reg, err := s.d.Registries.LoadRegistry(sp.Layout.Root())
	if err != nil {
		return Status{}, err
	}
	problems, err := s.problems(ctx, sp, reg)
	if err != nil {
		return Status{}, err
	}
	st := Status{ID: sp.Config.ID.String(), Root: sp.Layout.Root(), MainBranch: sp.Config.MainBranch,
		Branches: []BranchStatus{}, Problems: problems}
	for _, e := range reg.Entries() {
		base, _ := instance.PortsFor(sp.Config.Ports, e.Slot, 0)
		bs := BranchStatus{Name: e.Name.String(), Slot: e.Slot, Suffix: e.Name.InstanceSuffix().String(),
			PortBase: base.Base, Worktree: sp.Layout.Worktree(e.Name.Cell())}
		if records, err := reg.Verifications(e.Name); err == nil && len(records) > 0 {
			last := records[len(records)-1]
			bs.LastVerify = &VerifyInfo{Commit: last.Commit, Result: string(last.Result), Reason: last.Reason, Time: last.Time}
		}
		st.Branches = append(st.Branches, bs)
	}
	return st, nil
}

func (s *Service) checkConsistency(ctx context.Context, sp spaceapp.Space, reg *branch.Registry) error {
	problems, err := s.problems(ctx, sp, reg)
	if err != nil {
		return err
	}
	if len(problems) > 0 {
		return fmt.Errorf("开发空间与登记表不一致：%s", strings.Join(problems, "；"))
	}
	return nil
}

// problems 比对 git 登记的工作树与登记表，并检查端口参数，返回发现的问题。
func (s *Service) problems(ctx context.Context, sp spaceapp.Space, reg *branch.Registry) ([]string, error) {
	var problems []string
	if err := reg.CheckPorts(sp.Config.Ports); err != nil {
		problems = append(problems, err.Error())
	}

	expected := map[string]string{
		space.PathKey(sp.Layout.SourceRepo()):                      sp.Config.MainBranch,
		space.PathKey(sp.Layout.Worktree(space.IntegrationCell())): space.IntegrationBranch,
	}
	paths := map[string]string{}
	for _, key := range []string{sp.Layout.SourceRepo(), sp.Layout.Worktree(space.IntegrationCell())} {
		paths[space.PathKey(key)] = key
	}
	for _, e := range reg.Entries() {
		wt := sp.Layout.Worktree(e.Name.Cell())
		expected[space.PathKey(wt)] = e.Name.String()
		paths[space.PathKey(wt)] = wt
	}

	actual, err := s.d.Git.WorktreeBranches(ctx, sp.Layout.SourceRepo())
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for path, b := range actual {
		key := space.PathKey(path)
		seen[key] = true
		want, ok := expected[key]
		switch {
		case !ok:
			problems = append(problems, fmt.Sprintf("未登记的工作树 %s（分支 %s）", path, b))
		case b != want:
			problems = append(problems, fmt.Sprintf("工作树 %s 应在分支 %s 上，实际在 %q", path, want, b))
		}
	}
	for key, want := range expected {
		if !seen[key] {
			problems = append(problems, fmt.Sprintf("登记的工作树 %s（分支 %s）不存在", paths[key], want))
		}
	}
	sort.Strings(problems)
	return problems, nil
}
