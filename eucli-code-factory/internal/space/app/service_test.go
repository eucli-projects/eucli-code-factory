package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	space "eucli-code-factory/internal/space/domain"
)

type fakeGit struct{ failClone bool }

func (g *fakeGit) Clone(_ context.Context, _, dest string) error {
	if g.failClone {
		return errors.New("clone 失败")
	}
	return os.MkdirAll(dest, 0o755)
}
func (g *fakeGit) InitRepo(_ context.Context, dir, _ string) error {
	return os.MkdirAll(filepath.Join(dir, ".git"), 0o755)
}
func (g *fakeGit) CurrentBranch(context.Context, string) (string, error)   { return "trunk", nil }
func (g *fakeGit) SetConfig(context.Context, string, string, string) error { return nil }

type memFiles struct {
	mu       sync.Mutex
	m        map[string]space.Config
	migrated []string
}

func (f *memFiles) Migrate(root string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.migrated = append(f.migrated, space.PathKey(root))
	return nil
}
func (f *memFiles) LoadConfig(root string) (space.Config, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.m[space.PathKey(root)]
	if !ok {
		return space.Config{}, fmt.Errorf("%s 没有配置", root)
	}
	return c, nil
}
func (f *memFiles) SaveConfig(root string, c space.Config) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.m[space.PathKey(root)] = c
	return nil
}

type memDirectory struct{ list []space.Registration }

func (d *memDirectory) LoadSpaces() ([]space.Registration, error) {
	return append([]space.Registration(nil), d.list...), nil
}
func (d *memDirectory) SaveSpaces(l []space.Registration) error {
	d.list = append([]space.Registration(nil), l...)
	return nil
}

type osDirs struct{}

func (osDirs) Ensure(paths ...string) error {
	for _, p := range paths {
		if err := os.MkdirAll(p, 0o755); err != nil {
			return err
		}
	}
	return nil
}
func (osDirs) Remove(path string) error { return os.RemoveAll(path) }
func (osDirs) Exists(path string) (bool, error) {
	_, err := os.Stat(path)
	return err == nil, nil
}

// locks 模拟操作系统文件锁：同一路径同时只能被持有一次。
type locks struct {
	mu   sync.Mutex
	held map[string]bool
}

type releaser func() error

func (r releaser) Close() error { return r() }

func (l *locks) lock(path string) (io.Closer, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	key := space.PathKey(path)
	if l.held[key] {
		return nil, errors.New("锁已被持有")
	}
	l.held[key] = true
	return releaser(func() error {
		l.mu.Lock()
		defer l.mu.Unlock()
		delete(l.held, key)
		return nil
	}), nil
}

type countingInit struct{ spaces []Space }

func (c *countingInit) InitSpace(_ context.Context, sp Space) error {
	c.spaces = append(c.spaces, sp)
	return nil
}

type env struct {
	git   *fakeGit
	files *memFiles
	dir   *memDirectory
	locks *locks
	init  *countingInit
}

func newEnv() *env {
	return &env{git: &fakeGit{}, files: &memFiles{m: map[string]space.Config{}}, dir: &memDirectory{},
		locks: &locks{held: map[string]bool{}}, init: &countingInit{}}
}

// service 创建一个服务器实例；同一 env 上的多个实例模拟多个服务器。
func (e *env) service(id space.ID) *Service {
	return New(Deps{
		Git: e.git, Files: e.files, Dirs: osDirs{}, Directory: e.dir, Lock: e.locks.lock,
		NewID:        func() (space.ID, error) { return id, nil },
		Canonical:    func(p string) (string, error) { return filepath.Clean(p), nil },
		Initializers: []Initializer{e.init},
	})
}

const testID space.ID = "0123456789abcdef"

func TestInitCreatesLayoutAndRegisters(t *testing.T) {
	e := newEnv()
	s := e.service(testID)
	parent := t.TempDir()

	reg, err := s.Init(context.Background(), `https://example.com/owner/my-app.git`, parent)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(parent, "my-app-dev-space")
	if reg.ID != testID || reg.Root != root {
		t.Fatalf("登记不对：%+v", reg)
	}
	l := space.NewLayout(root, "my-app")
	for _, p := range []string{l.SourceRepo(), l.RegistryDir(), l.Worktree(space.MainCell()),
		filepath.Join(root, "worktrees"), l.ManagementTasks(), l.ManagementArchive()} {
		if ok, _ := (osDirs{}).Exists(p); !ok {
			t.Errorf("缺少 %s", p)
		}
	}
	for _, p := range []string{filepath.Join(root, "runtime"), filepath.Join(root, "shared")} {
		if ok, _ := (osDirs{}).Exists(p); ok {
			t.Errorf("新建开发空间不应生成 %s", p)
		}
	}
	cfg, err := e.files.LoadConfig(root)
	if err != nil || cfg.MainBranch != "trunk" || cfg.Repo != "my-app" {
		t.Fatalf("配置不对：%+v，%v", cfg, err)
	}
	if len(e.init.spaces) != 1 || len(e.dir.list) != 1 {
		t.Fatalf("应调用一次初始化并登记一次：%v，%v", e.init.spaces, e.dir.list)
	}
	if sp := e.init.spaces[0]; sp.Config != cfg || sp.Layout != l {
		t.Fatalf("初始化器收到的开发空间不对：%+v", sp)
	}

	if _, err := s.Init(context.Background(), `https://example.com/owner/my-app.git`, parent); err == nil ||
		!strings.Contains(err.Error(), "已存在") {
		t.Fatalf("目标已存在时应拒绝，实际：%v", err)
	}
}

func TestInitCleansUpOnFailure(t *testing.T) {
	e := newEnv()
	e.git.failClone = true
	parent := t.TempDir()
	if _, err := e.service(testID).Init(context.Background(), `E:\src\my-app`, parent); err == nil {
		t.Fatal("clone 失败时应当报错")
	}
	if ok, _ := (osDirs{}).Exists(filepath.Join(parent, "my-app-dev-space")); ok {
		t.Fatal("失败后应清理本次创建的开发空间文件夹")
	}
	if len(e.dir.list) != 0 {
		t.Fatal("失败时不应登记")
	}
}

func TestOneServerPerSpace(t *testing.T) {
	e := newEnv()
	first := e.service(testID)
	reg, err := first.Init(context.Background(), `E:\src\my-app`, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	second := e.service(testID)
	if _, err := second.Open(reg.ID); err == nil || !strings.Contains(err.Error(), "无法接管") {
		t.Fatalf("另一个服务器不应能接管，实际：%v", err)
	}
	if err := first.Unregister(reg.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := second.Register(reg.Root); err != nil {
		t.Fatalf("取消登记释放锁后，另一个服务器应能接管：%v", err)
	}
}

func TestRegisterAndOpenChecks(t *testing.T) {
	e := newEnv()
	s := e.service(testID)
	reg, err := s.Init(context.Background(), `E:\src\my-app`, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	// 搬移：旧路径下找不到开发空间。
	moved := filepath.Join(t.TempDir(), "moved-dev-space")
	if err := os.Rename(reg.Root, moved); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(reg.ID); err == nil || !strings.Contains(err.Error(), "重新登记") {
		t.Fatalf("搬移后应提示重新登记，实际：%v", err)
	}
	cfg, _ := e.files.LoadConfig(reg.Root)
	_ = e.files.SaveConfig(moved, cfg)
	if _, err := s.Register(moved); err != nil {
		t.Fatal(err)
	}
	if len(e.dir.list) != 1 || e.dir.list[0].Root != moved {
		t.Fatalf("相同 ID 重新登记应只更新路径：%+v", e.dir.list)
	}
	if _, err := s.Open(reg.ID); err != nil {
		t.Fatalf("重新登记后应能打开：%v", err)
	}

	// 同一路径上的配置被换成了另一个 ID。
	other := cfg
	other.ID = "fedcba9876543210"
	_ = e.files.SaveConfig(moved, other)
	if _, err := s.Open(reg.ID); err == nil || !strings.Contains(err.Error(), "不符") {
		t.Fatalf("ID 不符应当报错，实际：%v", err)
	}
	if _, err := s.Register(moved); err == nil || !strings.Contains(err.Error(), "另一个开发空间") {
		t.Fatalf("同一路径登记为不同 ID 应当报错，实际：%v", err)
	}
}

func TestResolve(t *testing.T) {
	e := newEnv()
	s := e.service(testID)
	reg, err := s.Init(context.Background(), `E:\src\my-app`, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]Area{
		filepath.Join(reg.Root, "my-app", "src"):                         AreaSourceRepo,
		filepath.Join(reg.Root, "worktrees", "012-a", "x", "pkg", "sub"): AreaBranch,
		filepath.Join(reg.Root, "management"):                            AreaOther,
		reg.Root:                                                         AreaOther,
	}
	for dir, want := range cases {
		loc, err := s.Resolve(dir)
		if err != nil || loc.Area != want {
			t.Errorf("Resolve(%s) = %s，%v；应为 %s", dir, loc.Area, err, want)
		}
	}
	loc, _ := s.Resolve(filepath.Join(reg.Root, "worktrees", "012-a", "x"))
	if loc.Task != "012-a" || loc.Topic != "x" {
		t.Errorf("分支位置不对：%+v", loc)
	}
	if _, err := s.Resolve(t.TempDir()); err == nil {
		t.Error("开发空间以外的目录应当报错")
	}
}
