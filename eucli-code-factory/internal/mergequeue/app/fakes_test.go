package app

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	adapter "eucli-code-factory/internal/adapter/domain"
	mergequeue "eucli-code-factory/internal/mergequeue/domain"
	seedapp "eucli-code-factory/internal/seed/app"
	spaceapp "eucli-code-factory/internal/space/app"
	space "eucli-code-factory/internal/space/domain"
)

const spaceID space.ID = "0123456789abcdef"

// commitOf 由文字生成确定的 40 位提交号。
func commitOf(s string) string {
	sum := sha1.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

// memQueues 以持久化形态保存合并队列，读写都经过 State 与 RestoreQueue。
type memQueues struct {
	states map[string]mergequeue.QueueState
}

func newMemQueues() *memQueues { return &memQueues{states: map[string]mergequeue.QueueState{}} }

func (m *memQueues) LoadQueue(root string) (*mergequeue.Queue, error) {
	s, ok := m.states[root]
	if !ok {
		return nil, errors.New("没有合并队列状态")
	}
	return mergequeue.RestoreQueue(s)
}

func (m *memQueues) SaveQueue(root string, q *mergequeue.Queue) error {
	m.states[root] = q.State()
	return nil
}

// fakeSpaces 记录是否处于串行化内，用来检查不该在串行化内进行的调用。
type fakeSpaces struct {
	sp     spaceapp.Space
	mu     sync.Mutex
	inside bool
}

func (f *fakeSpaces) Open(id space.ID) (spaceapp.Space, error) {
	if id != spaceID {
		return spaceapp.Space{}, fmt.Errorf("开发空间 %s 未登记", id)
	}
	return f.sp, nil
}

func (f *fakeSpaces) Serialize(_ space.ID, fn func() error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.inside = true
	defer func() { f.inside = false }()
	return fn()
}

// fakeGit 用内存模拟 git：引用、各工作树所在分支与当前提交。每个提交记录它包含的内容
// （main 的初始提交与叠加进来的分支提交），据此模拟合并、冲突与快进。
type fakeGit struct {
	branchOf  map[string]string   // 工作树 → 所在分支
	refs      map[string]string   // 引用 → 提交号
	heads     map[string]string   // 工作树 → 当前提交（源码仓库以 main 引用为准）
	contents  map[string][]string // 提交号 → 包含的提交
	ancestors map[string][]string // 提交号 → 祖先提交
	conflicts map[string]string   // 分支提交 → 与它冲突的分支提交
	messages  []string
	cleans    int
	mainRef   string
	repo      string
}

func (g *fakeGit) CurrentBranch(_ context.Context, dir string) (string, error) {
	return g.branchOf[dir], nil
}

func (g *fakeGit) BranchExists(_ context.Context, _, b string) (bool, error) {
	_, ok := g.refs["refs/heads/"+b]
	return ok, nil
}

func (g *fakeGit) ResolveCommit(_ context.Context, _, ref string) (string, error) {
	c, ok := g.refs[ref]
	if !ok {
		return "", fmt.Errorf("找不到引用 %s", ref)
	}
	return c, nil
}

func (g *fakeGit) ResetHard(_ context.Context, dir, commit string) error {
	if _, ok := g.contents[commit]; !ok {
		return fmt.Errorf("提交 %s 不存在", commit)
	}
	g.heads[dir] = commit
	return nil
}

func (g *fakeGit) Clean(context.Context, string) error {
	g.cleans++
	return nil
}

func (g *fakeGit) Merge(_ context.Context, dir, commit, message string) (string, []string, error) {
	head := g.heads[dir]
	have := g.contents[head]
	if slices.Contains(have, commit) {
		return head, nil, nil
	}
	if other, ok := g.conflicts[commit]; ok && slices.Contains(have, other) {
		return "", []string{"shared.go"}, nil
	}
	next := commitOf(head + "+" + commit)
	g.contents[next] = append(append([]string(nil), have...), commit)
	g.ancestors[next] = append(append([]string(nil), g.ancestors[head]...), head)
	g.heads[dir] = next
	g.messages = append(g.messages, message)
	return next, nil, nil
}

func (g *fakeGit) FastForward(_ context.Context, dir, commit string) error {
	if dir != g.repo {
		return fmt.Errorf("只应在源码仓库上快进，实际是 %s", dir)
	}
	if !slices.Contains(g.ancestors[commit], g.refs[g.mainRef]) {
		return errors.New("不能快进")
	}
	g.refs[g.mainRef] = commit
	return nil
}

// includes 判断提交是否包含某个分支提交。
func (g *fakeGit) includes(commit, branchCommit string) bool {
	return slices.Contains(g.contents[commit], branchCommit)
}

type fakeManifests struct{ err error }

func (m *fakeManifests) LoadManifest(string) (adapter.Manifest, error) {
	if m.err != nil {
		return adapter.Manifest{}, m.err
	}
	return adapter.Manifest{AppName: "mini", Ports: 2}, nil
}

// fakeTester 按 integration 当前提交包含的分支提交判定成败。
type fakeTester struct {
	git      *fakeGit
	bad      map[string]bool // 单独就会失败的分支提交
	badPairs [][2]string     // 同时出现就会失败的分支提交
	tested   []string        // 每次测试时 integration 的提交号
	contexts []adapter.Context
	during   func()
}

func (t *fakeTester) Run(_ context.Context, _ adapter.Manifest, c adapter.Context) error {
	if t.during != nil {
		t.during()
	}
	head := t.git.heads[c.Worktree]
	t.tested = append(t.tested, head)
	t.contexts = append(t.contexts, c)
	for _, included := range t.git.contents[head] {
		if t.bad[included] {
			return fmt.Errorf("test 失败：%s 有问题", included[:7])
		}
	}
	for _, p := range t.badPairs {
		if t.git.includes(head, p[0]) && t.git.includes(head, p[1]) {
			return errors.New("test 失败：组合后有问题")
		}
	}
	return nil
}

// fakeBranches 模拟分支用例：可排队的分支及其当前提交、退役。
type fakeBranches struct {
	t          *testing.T
	spaces     *fakeSpaces
	queues     *memQueues
	queueable  map[string]string // 分支 → 当前提交
	refuse     map[string]error  // 分支 → 不能排队的原因
	retireErr  map[string]error
	retired    []string
	retiredInQ []bool // 退役时分支是否仍在合并队列中
}

func (b *fakeBranches) CheckQueueable(_ context.Context, _ space.ID, name string) (string, error) {
	if err := b.refuse[name]; err != nil {
		return "", err
	}
	c, ok := b.queueable[name]
	if !ok {
		return "", fmt.Errorf("分支 %s 未登记", name)
	}
	return c, nil
}

func (b *fakeBranches) RetireMerged(_ context.Context, _ space.ID, name string) error {
	if b.spaces.inside {
		b.t.Errorf("不应在串行化内退役分支 %s", name)
	}
	q, err := b.queues.LoadQueue(b.spaces.sp.Layout.Root())
	if err != nil {
		return err
	}
	inQueue := false
	for _, it := range q.Items() {
		inQueue = inQueue || it.Branch.String() == name
	}
	b.retiredInQ = append(b.retiredInQ, inQueue)
	if err := b.retireErr[name]; err != nil {
		return err
	}
	b.retired = append(b.retired, name)
	return nil
}

type fixture struct {
	svc       *Service
	sp        spaceapp.Space
	spaces    *fakeSpaces
	queues    *memQueues
	git       *fakeGit
	manifests *fakeManifests
	tester    *fakeTester
	branches  *fakeBranches
	seeds     *fakeSeeds
	main0     string
	clock     time.Time
}

// fakeSeeds 模拟种子更新：返回预设的结果，并记录更新时 main 的位置与轮次记录数。
type fakeSeeds struct {
	t       *testing.T
	git     *fakeGit
	queues  *memQueues
	spaces  *fakeSpaces
	result  seedapp.UpdateResult
	err     error
	mains   []string // 每次更新时 main 的提交号
	records []int    // 每次更新时已写入的轮次数
}

func (s *fakeSeeds) Update(_ context.Context, id space.ID) (seedapp.UpdateResult, error) {
	if id != spaceID {
		s.t.Errorf("种子更新的开发空间不对：%s", id)
	}
	if s.spaces.inside {
		s.t.Error("不应在串行化内更新种子")
	}
	s.mains = append(s.mains, s.git.refs[s.git.mainRef])
	q, err := s.queues.LoadQueue(s.spaces.sp.Layout.Root())
	if err != nil {
		return seedapp.UpdateResult{}, err
	}
	s.records = append(s.records, len(q.Rounds()))
	return s.result, s.err
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	cfg, err := space.NewConfig(spaceID, "my-app", "trunk")
	if err != nil {
		t.Fatal(err)
	}
	sp := spaceapp.Space{Config: cfg, Layout: space.NewLayout(t.TempDir(), "my-app")}
	repo, integration := sp.Layout.SourceRepo(), sp.Layout.Worktree(space.IntegrationCell())
	main0 := commitOf("main0")
	g := &fakeGit{
		branchOf:  map[string]string{repo: "trunk", integration: space.IntegrationBranch},
		refs:      map[string]string{"refs/heads/trunk": main0},
		heads:     map[string]string{integration: main0},
		contents:  map[string][]string{main0: {main0}},
		ancestors: map[string][]string{},
		conflicts: map[string]string{},
		mainRef:   "refs/heads/trunk",
		repo:      repo,
	}
	spaces := &fakeSpaces{sp: sp}
	queues := newMemQueues()
	f := &fixture{sp: sp, spaces: spaces, queues: queues, git: g, manifests: &fakeManifests{},
		tester: &fakeTester{git: g, bad: map[string]bool{}}, main0: main0,
		clock: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)}
	f.branches = &fakeBranches{t: t, spaces: spaces, queues: queues, queueable: map[string]string{},
		refuse: map[string]error{}, retireErr: map[string]error{}}
	f.seeds = &fakeSeeds{t: t, git: g, queues: queues, spaces: spaces,
		result: seedapp.UpdateResult{Applicable: true, Seed: &seedapp.SeedInfo{Number: 1, SchemaVersion: 1}}}
	f.svc = New(Deps{Spaces: spaces, Queues: queues, Git: g, Branches: f.branches, Manifests: f.manifests,
		Tester: f.tester, Seeds: f.seeds, Now: f.now})
	if err := (QueueInitializer{Queues: queues, Git: fakeHeads{heads: map[string]string{repo: main0}}}).
		InitSpace(context.Background(), sp); err != nil {
		t.Fatal(err)
	}
	return f
}

// now 每次调用前进一秒，使一轮有耗时。
func (f *fixture) now() time.Time {
	f.clock = f.clock.Add(time.Second)
	return f.clock
}

// addBranch 建出分支，当前提交由名字生成，且已自测通过可以排队。
func (f *fixture) addBranch(name string) string {
	c := commitOf(name)
	f.git.refs["refs/heads/"+name] = c
	f.git.contents[c] = []string{c}
	f.branches.queueable[name] = c
	return c
}

func (f *fixture) enqueue(t *testing.T, names ...string) {
	t.Helper()
	for _, n := range names {
		if _, err := f.svc.Enqueue(context.Background(), spaceID, n); err != nil {
			t.Fatal(err)
		}
	}
}

func (f *fixture) queue(t *testing.T) *mergequeue.Queue {
	t.Helper()
	q, err := f.queues.LoadQueue(f.sp.Layout.Root())
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func (f *fixture) mainCommit() string { return f.git.refs[f.git.mainRef] }

func (f *fixture) integrationHead() string {
	return f.git.heads[f.sp.Layout.Worktree(space.IntegrationCell())]
}
