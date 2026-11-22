package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"eucli-code-factory/internal/infra/store"
	spaceapp "eucli-code-factory/internal/space/app"
	space "eucli-code-factory/internal/space/domain"
	task "eucli-code-factory/internal/task/domain"
)

type fakeSpaces struct {
	sp spaceapp.Space
}

func (f fakeSpaces) Open(space.ID) (spaceapp.Space, error)          { return f.sp, nil }
func (f fakeSpaces) Serialize(_ space.ID, fn func() error) error    { return fn() }

type fakeBranches struct {
	byTask map[string][]string
}

func (f *fakeBranches) BranchesForTask(_ string, taskName string) ([]string, error) {
	return f.byTask[taskName], nil
}

func TestTaskLifecycleAndActiveBranchGuard(t *testing.T) {
	root := t.TempDir()
	id, err := space.ParseID("0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := space.NewConfig(id, "demo", "main")
	if err != nil {
		t.Fatal(err)
	}
	sp := spaceapp.Space{Config: cfg, Layout: space.NewLayout(root, "demo")}
	branches := &fakeBranches{byTask: map[string][]string{}}
	svc := New(Deps{Spaces: fakeSpaces{sp: sp}, Branches: branches, Dirs: store.Dirs{}})

	// 1. 顺序顺延建目录
	t1, err := svc.NewTask(id, "sync-engine")
	if err != nil || t1.Name != "001-sync-engine" || t1.Status != task.StatusActive {
		t.Fatalf("NewTask 1 失败：(%+v, %v)", t1, err)
	}
	t2, err := svc.NewTask(id, "ui-polish")
	if err != nil || t2.Name != "002-ui-polish" {
		t.Fatalf("NewTask 2 失败：(%+v, %v)", t2, err)
	}

	// 在 001 任务目录中自由写入文档，验证归档时原样保留
	notePath := filepath.Join(t1.Path, "design.md")
	if err := os.WriteFile(notePath, []byte("# design\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 2. 存在活跃分支时拦截归档
	branches.byTask["001-sync-engine"] = []string{"001-sync-engine/storage"}
	if _, err := svc.Archive(id, "001-sync-engine"); err == nil || !strings.Contains(err.Error(), "001-sync-engine/storage") {
		t.Fatalf("有活跃分支时应拦截归档，实际：%v", err)
	}

	// 3. 分支收尾后允许归档，并保留目录内文档
	delete(branches.byTask, "001-sync-engine")
	arch, err := svc.Archive(id, "001-sync-engine")
	if err != nil || arch.Status != task.StatusArchived {
		t.Fatalf("Archive 失败：(%+v, %v)", arch, err)
	}
	if raw, err := os.ReadFile(filepath.Join(arch.Path, "design.md")); err != nil || string(raw) != "# design\n" {
		t.Fatalf("归档后文档未保留：(%q, %v)", string(raw), err)
	}

	// 4. 再建新任务时综合 active 与 archive 编号顺延到 003，绝不撞号
	t3, err := svc.NewTask(id, "report")
	if err != nil || t3.Name != "003-report" {
		t.Fatalf("归档后再建任务应顺延到 003-report，实际：(%+v, %v)", t3, err)
	}

	// 5. 列表筛选
	active, err := svc.List(id, "active")
	if err != nil || len(active) != 2 || active[0].Name != "002-ui-polish" || active[1].Name != "003-report" {
		t.Fatalf("active 列表异常：(%+v, %v)", active, err)
	}
	archived, err := svc.List(id, "archived")
	if err != nil || len(archived) != 1 || archived[0].Name != "001-sync-engine" {
		t.Fatalf("archived 列表异常：(%+v, %v)", archived, err)
	}
	all, err := svc.List(id, "all")
	if err != nil || len(all) != 3 {
		t.Fatalf("all 列表异常：(%+v, %v)", all, err)
	}
}
