package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	adapter "eucli-code-factory/internal/adapter/domain"
	instanceapp "eucli-code-factory/internal/instance/app"
	seed "eucli-code-factory/internal/seed/domain"
	spaceapp "eucli-code-factory/internal/space/app"
	space "eucli-code-factory/internal/space/domain"
)

const spaceID space.ID = "0123456789abcdef"

var fakeDigest = strings.Repeat("d", 64)

// events 按发生顺序记录适配器命令与种子存储操作，用来检查步骤的先后。
type events struct{ list []string }

func (e *events) add(format string, args ...any) {
	e.list = append(e.list, fmt.Sprintf(format, args...))
}

func (e *events) String() string { return strings.Join(e.list, " → ") }

// fakeAdapter 按命令返回预设的结果，没有预设时返回 ok（seed-version 默认返回 not-applicable），并记录调用与注入信息。
type fakeAdapter struct {
	ev       *events
	results  map[adapter.Command]adapter.Outcome
	errs     map[adapter.Command]error
	contexts []adapter.Context
	logPaths []string
}

func newFakeAdapter(ev *events) *fakeAdapter {
	return &fakeAdapter{ev: ev, results: map[adapter.Command]adapter.Outcome{}, errs: map[adapter.Command]error{}}
}

func (a *fakeAdapter) Run(_ context.Context, _ adapter.Manifest, cmd adapter.Command, c adapter.Context,
	_ time.Duration, logPath string) (adapter.Outcome, error) {
	a.ev.add("%s", cmd)
	a.contexts = append(a.contexts, c)
	a.logPaths = append(a.logPaths, logPath)
	if err := a.errs[cmd]; err != nil {
		return adapter.Outcome{}, err
	}
	if out, ok := a.results[cmd]; ok {
		return out, nil
	}
	if cmd == adapter.CmdSeedVersion {
		return notApplicable(), nil
	}
	return adapter.Outcome{Status: adapter.StatusOK}, nil
}

func version(v int) adapter.Outcome {
	return adapter.Outcome{Status: adapter.StatusOK, Data: json.RawMessage(`{"version":` + strconv.Itoa(v) + `}`)}
}

func seedVersion(v string) adapter.Outcome {
	data, _ := json.Marshal(map[string]string{"version": v})
	return adapter.Outcome{Status: adapter.StatusOK, Data: data}
}

func notApplicable() adapter.Outcome { return adapter.Outcome{Status: adapter.StatusNotApplicable} }

func failed(reason string) adapter.Outcome {
	return adapter.Outcome{Status: adapter.StatusFailed, Reason: reason}
}

type noDirs struct{}

func (noDirs) Ensure(...string) error { return nil }
func (noDirs) Reset(string) error     { return nil }

func freeGate(context.Context) (func(), error) { return func() {}, nil }

func fastTimeouts() instanceapp.Timeouts {
	t := instanceapp.DefaultTimeouts()
	t.Ready, t.HealthInterval = 100*time.Millisecond, 5*time.Millisecond
	return t
}

func newSteps(a *fakeAdapter) *instanceapp.Steps {
	return instanceapp.NewSteps(a, noDirs{}, freeGate, fastTimeouts())
}

// copied 是一次种子复制。
type copied struct {
	dir    string
	number int
	dest   string
}

// saved 是一次种子保存。
type saved struct {
	dir  string
	seed seed.Seed
	src  string
}

// fakeStore 在内存中保存种子，并记录操作。
type fakeStore struct {
	ev       *events
	seeds    []seed.Seed
	loadErr  error
	copyErr  error
	clearErr error
	loads    int
	clears   []string
	copies   []copied
	saves    []saved
}

func (s *fakeStore) LoadSeeds(string) (seed.Catalog, error) {
	s.loads++
	if s.loadErr != nil {
		return seed.Catalog{}, s.loadErr
	}
	return seed.NewCatalog(s.seeds)
}

func (s *fakeStore) CopySeedData(dir string, number int, dest string) error {
	s.ev.add("copy %d", number)
	s.copies = append(s.copies, copied{dir, number, dest})
	return s.copyErr
}

func (s *fakeStore) SaveSeed(dir string, sd seed.Seed, src string) (seed.Seed, error) {
	s.ev.add("save %d", sd.Number)
	sd.Label.Digest = fakeDigest
	s.saves = append(s.saves, saved{dir, sd, src})
	s.seeds = append(s.seeds, sd)
	return sd, nil
}

func (s *fakeStore) ClearStaging(dir string) error {
	s.ev.add("clear")
	s.clears = append(s.clears, dir)
	return s.clearErr
}

// seeds 依次以 schemas 为 schema 版本生成序号从 1 起的种子。
func seeds(schemas ...int) []seed.Seed {
	var list []seed.Seed
	for i, s := range schemas {
		list = append(list, seed.Seed{Number: i + 1, Label: seed.Label{
			Schema: s, Mode: seed.ModeMigrate, Digest: fakeDigest,
			Commit: strings.Repeat("a", 40), Time: time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC),
		}})
	}
	return list
}

// seedsWithVersion 生成带基线脚本版本的种子。
func seedsWithVersion(number, schema int, seedVer string) seed.Seed {
	return seed.Seed{Number: number, Label: seed.Label{
		Schema: schema, SeedVersion: seedVer, Mode: seed.ModeMigrate, Digest: fakeDigest,
		Commit: strings.Repeat("a", 40), Time: time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC),
	}}
}

type fakeSpaces struct{ sp spaceapp.Space }

func (f fakeSpaces) Open(id space.ID) (spaceapp.Space, error) {
	if id != spaceID {
		return spaceapp.Space{}, fmt.Errorf("开发空间 %s 未登记", id)
	}
	return f.sp, nil
}

type fakeManifests struct{ worktrees []string }

func (m *fakeManifests) LoadManifest(worktree string) (adapter.Manifest, error) {
	m.worktrees = append(m.worktrees, worktree)
	return adapter.Manifest{AppName: "mini", Ports: 2}, nil
}

// fakeGit 返回源码仓库所在的分支与当前提交。
type fakeGit struct {
	repo   string
	branch string
	head   string
}

func (g fakeGit) CurrentBranch(_ context.Context, dir string) (string, error) {
	if dir != g.repo {
		return "", fmt.Errorf("只应读取源码仓库，实际是 %s", dir)
	}
	return g.branch, nil
}

func (g fakeGit) Head(_ context.Context, dir string) (string, error) {
	if dir != g.repo {
		return "", fmt.Errorf("只应读取源码仓库，实际是 %s", dir)
	}
	return g.head, nil
}

// fixture 是种子服务的测试环境。
type fixture struct {
	sp        spaceapp.Space
	ev        *events
	adapter   *fakeAdapter
	store     *fakeStore
	manifests *fakeManifests
	git       fakeGit
	now       time.Time
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	cfg, err := space.NewConfig(spaceID, "my-app", "trunk")
	if err != nil {
		t.Fatal(err)
	}
	sp := spaceapp.Space{Config: cfg, Layout: space.NewLayout(t.TempDir(), "my-app")}
	ev := &events{}
	return &fixture{sp: sp, ev: ev, adapter: newFakeAdapter(ev), store: &fakeStore{ev: ev}, manifests: &fakeManifests{},
		git: fakeGit{repo: sp.Layout.SourceRepo(), branch: "trunk", head: strings.Repeat("b", 40)},
		now: time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC)}
}

func (f *fixture) service() *Service {
	return New(Deps{Spaces: fakeSpaces{f.sp}, Manifests: f.manifests, Git: f.git, Store: f.store,
		Steps: newSteps(f.adapter), Now: func() time.Time { return f.now }})
}

func (f *fixture) update() (UpdateResult, error) {
	return f.service().Update(context.Background(), spaceID)
}

func (f *fixture) rebuild() (UpdateResult, error) {
	return f.service().Rebuild(context.Background(), spaceID)
}

func (f *fixture) seedsDir() string { return f.sp.Layout.Shared().Seeds }

func (f *fixture) dataRoot() string { return f.sp.Layout.Runtime(space.MainCell()).Instance }

var errBoom = errors.New("boom")
