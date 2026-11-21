package app

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	adapter "eucli-code-factory/internal/adapter/domain"
	seed "eucli-code-factory/internal/seed/domain"
	space "eucli-code-factory/internal/space/domain"
)

// built 是每次更新或重铸都要经过的前几步：清理临时目录、准备依赖、构建、取得 schema 版本与基线脚本版本。
const built = "clear → deps → build → schema-version → seed-version"

func TestUpdateNotApplicable(t *testing.T) {
	f := newFixture(t)
	f.adapter.results[adapter.CmdSchemaVersion] = notApplicable()
	f.store.seeds = seeds(1)

	res, err := f.update()
	if err != nil {
		t.Fatal(err)
	}
	if res.Applicable || res.UpToDate || res.Seed != nil || res.Skipped == "" {
		t.Fatalf("应用没有 schema 时应说明不适用：%+v", res)
	}
	if want := "clear → deps → build → schema-version"; f.ev.String() != want || f.store.loads != 0 {
		t.Fatalf("不适用时构建后即结束，不读取种子：%s", f.ev)
	}
}

func TestUpdateUpToDate(t *testing.T) {
	f := newFixture(t)
	f.adapter.results[adapter.CmdSchemaVersion] = version(3)
	f.store.seeds = seeds(1, 3)

	res, err := f.update()
	if err != nil {
		t.Fatal(err)
	}
	if !res.Applicable || !res.UpToDate || res.Seed != nil || !strings.Contains(res.Skipped, "种子 2") {
		t.Fatalf("最新种子的 schema 版本不低于应用时应说明已是最新：%+v", res)
	}
	if f.ev.String() != built || len(f.store.saves) != 0 {
		t.Fatalf("已是最新时不迁移、不保存：%s", f.ev)
	}
}

func TestUpdateFromEmptyDataRoot(t *testing.T) {
	f := newFixture(t)
	f.adapter.results[adapter.CmdSchemaVersion] = version(1)

	res, err := f.update()
	if err != nil {
		t.Fatal(err)
	}
	if want := built + " → migrate → start → health → stop → save 1"; f.ev.String() != want {
		t.Fatalf("没有种子时从空数据根迁移、冒烟后保存：%s，应为 %s", f.ev, want)
	}
	want := seed.Seed{Number: 1, Label: seed.Label{
		Schema: 1, Mode: seed.ModeMigrate, Digest: fakeDigest, Commit: f.git.head, Time: f.now,
	}}
	if len(f.store.saves) != 1 || f.store.saves[0] != (saved{f.seedsDir(), want, f.dataRoot()}) {
		t.Fatalf("应把 main 的数据根存为第 1 号种子：%+v", f.store.saves)
	}
	if !res.Applicable || res.UpToDate || res.Skipped != "" || res.Seed == nil || *res.Seed != seedInfo(want) {
		t.Fatalf("结果应给出新种子：%+v", res)
	}

	main := space.MainCell()
	for _, c := range f.adapter.contexts {
		if c.Worktree != f.sp.Layout.SourceRepo() || c.Runtime != f.sp.Layout.Runtime(main) || c.Shared != f.sp.Layout.Shared() ||
			c.Suffix != "main" || c.PortBase != 20000 || c.PortCount != 2 {
			t.Fatalf("应在源码仓库上用 main 的运行区、槽位 0 与后缀 main：%+v", c)
		}
	}
	if len(f.manifests.worktrees) != 1 || f.manifests.worktrees[0] != f.sp.Layout.SourceRepo() {
		t.Fatalf("应读取源码仓库的适配器清单：%v", f.manifests.worktrees)
	}
	logDir := UpdateLogDir(f.adapter.contexts[0])
	for _, p := range f.adapter.logPaths {
		if filepath.Dir(p) != logDir {
			t.Fatalf("日志应写入 %s，实际 %s", logDir, p)
		}
	}
}

func TestUpdateMigratesLatestSeed(t *testing.T) {
	f := newFixture(t)
	f.adapter.results[adapter.CmdSchemaVersion] = version(4)
	f.store.seeds = seeds(1, 3, 2)

	res, err := f.update()
	if err != nil {
		t.Fatal(err)
	}
	if want := built + " → copy 3 → migrate → start → health → stop → save 4"; f.ev.String() != want {
		t.Fatalf("应复制最新种子后迁移：%s，应为 %s", f.ev, want)
	}
	if f.store.copies[0] != (copied{f.seedsDir(), 3, f.dataRoot()}) {
		t.Fatalf("应把最新种子复制到 main 的数据根：%+v", f.store.copies)
	}
	if res.Seed == nil || res.Seed.Number != 4 || res.Seed.SchemaVersion != 4 || res.Seed.Mode != string(seed.ModeMigrate) {
		t.Fatalf("新种子的序号应为 4、schema 版本为 4、mode 为 migrate：%+v", res)
	}
}

func TestUpdateOnSeedVersionChangeCalibrates(t *testing.T) {
	f := newFixture(t)
	f.adapter.results[adapter.CmdSchemaVersion] = version(2)
	f.adapter.results[adapter.CmdSeedVersion] = seedVersion("v2")
	f.store.seeds = []seed.Seed{seedsWithVersion(1, 2, "v1")}

	res, err := f.update()
	if err != nil {
		t.Fatal(err)
	}
	if want := built + " → copy 1 → migrate → start → health → seed → stop → save 2"; f.ev.String() != want {
		t.Fatalf("基线脚本版本变化时应复制、迁移、启动并执行 seed 校准后保存：%s，应为 %s", f.ev, want)
	}
	if res.Seed == nil || res.Seed.Number != 2 || res.Seed.SchemaVersion != 2 || res.Seed.SeedVersion != "v2" ||
		res.Seed.Mode != string(seed.ModeMigrate) || res.Seed.DataDigest != fakeDigest {
		t.Fatalf("新种子信息不对：%+v", res.Seed)
	}

	// 基线脚本版本不再变化时跳过。
	f.ev.list = nil
	again, err := f.update()
	if err != nil {
		t.Fatal(err)
	}
	if !again.Applicable || !again.UpToDate || again.Seed != nil {
		t.Fatalf("schema 与基线版本均未变化时应跳过：%+v", again)
	}
}

func TestUpdateSeedCalibrationFailureStopsAndDoesNotSave(t *testing.T) {
	f := newFixture(t)
	f.adapter.results[adapter.CmdSchemaVersion] = version(1)
	f.adapter.results[adapter.CmdSeedVersion] = seedVersion("v1")
	f.adapter.results[adapter.CmdSeed] = failed("接口返回 500")

	_, err := f.update()
	if err == nil || !strings.Contains(err.Error(), "seed 失败：接口返回 500") {
		t.Fatalf("校准失败应报错，实际：%v", err)
	}
	if !strings.HasSuffix(f.ev.String(), "seed → stop") || len(f.store.saves) != 0 {
		t.Fatalf("校准失败时仍应停止实例，且不保存种子：%s", f.ev)
	}
}

func TestUpdateStopsOnCorruptLatestSeed(t *testing.T) {
	f := newFixture(t)
	f.adapter.results[adapter.CmdSchemaVersion] = version(2)
	f.store.seeds = seeds(1)
	f.store.copyErr = errors.New("种子 1 数据指纹不匹配")

	_, err := f.update()
	if err == nil || !strings.Contains(err.Error(), "指纹不匹配") {
		t.Fatalf("旧种子校验失败应报错，实际：%v", err)
	}
	if want := built + " → copy 1"; f.ev.String() != want || len(f.store.saves) != 0 {
		t.Fatalf("旧种子损坏时不应迁移或保存：%s", f.ev)
	}
}

func TestRebuildSkipsCopyAndCreatesCleanSeed(t *testing.T) {
	f := newFixture(t)
	f.adapter.results[adapter.CmdSchemaVersion] = version(2)
	f.adapter.results[adapter.CmdSeedVersion] = seedVersion("v1")
	f.store.seeds = []seed.Seed{seedsWithVersion(1, 2, "v1")}
	f.store.copyErr = errors.New("种子 1 已损坏")

	res, err := f.rebuild()
	if err != nil {
		t.Fatal(err)
	}
	if want := built + " → migrate → start → health → seed → stop → save 2"; f.ev.String() != want {
		t.Fatalf("从零重铸应跳过复制旧种子：%s，应为 %s", f.ev, want)
	}
	if len(f.store.copies) != 0 {
		t.Fatalf("从零重铸不应复制旧种子：%v", f.store.copies)
	}
	if res.Seed == nil || res.Seed.Number != 2 || res.Seed.Mode != string(seed.ModeRebuild) ||
		res.Seed.SeedVersion != "v1" || res.Seed.DataDigest != fakeDigest {
		t.Fatalf("重铸结果不对：%+v", res.Seed)
	}
}

func TestUpdateMigrateFailure(t *testing.T) {
	f := newFixture(t)
	f.adapter.results[adapter.CmdSchemaVersion] = version(2)
	f.adapter.results[adapter.CmdMigrate] = failed("迁移 7 出错")
	f.store.seeds = seeds(1)

	_, err := f.update()
	if err == nil || !strings.Contains(err.Error(), "migrate 失败：迁移 7 出错") || !strings.Contains(err.Error(), "日志") {
		t.Fatalf("迁移失败应报错并给出日志位置，实际：%v", err)
	}
	if want := built + " → copy 1 → migrate"; f.ev.String() != want {
		t.Fatalf("迁移失败后不应冒烟或保存：%s", f.ev)
	}
}

func TestUpdateSmokeFailureStopsAndDoesNotSave(t *testing.T) {
	f := newFixture(t)
	f.adapter.results[adapter.CmdSchemaVersion] = version(1)
	f.adapter.results[adapter.CmdHealth] = failed("端口未监听")

	_, err := f.update()
	if err == nil || !strings.Contains(err.Error(), "未就绪") {
		t.Fatalf("冒烟失败应报错，实际：%v", err)
	}
	if !strings.HasSuffix(f.ev.String(), "health → stop") || len(f.store.saves) != 0 {
		t.Fatalf("冒烟失败时仍应停止实例，且不保存种子：%s", f.ev)
	}
}

func TestUpdateClearsStagingFirst(t *testing.T) {
	f := newFixture(t)
	f.adapter.results[adapter.CmdSchemaVersion] = notApplicable()
	if _, err := f.update(); err != nil {
		t.Fatal(err)
	}
	if len(f.store.clears) != 1 || f.store.clears[0] != f.seedsDir() || f.ev.list[0] != "clear" {
		t.Fatalf("应先清理种子目录中残留的临时目录：%v，%s", f.store.clears, f.ev)
	}

	f = newFixture(t)
	f.store.clearErr = errBoom
	if _, err := f.update(); !errors.Is(err, errBoom) || f.ev.String() != "clear" {
		t.Fatalf("清理失败时应报错且不构建：%v，%s", err, f.ev)
	}
}

func TestUpdateRequiresSourceRepoOnMain(t *testing.T) {
	f := newFixture(t)
	f.git.branch = "012-a/x"
	_, err := f.update()
	if err == nil || !strings.Contains(err.Error(), "应在分支 trunk 上") {
		t.Fatalf("源码仓库不在 main 上时应报错，实际：%v", err)
	}
	if f.ev.String() != "clear" {
		t.Fatalf("不应构建：%s", f.ev)
	}
}

func TestList(t *testing.T) {
	f := newFixture(t)
	if list, err := f.service().List(spaceID); err != nil || list == nil || len(list) != 0 {
		t.Fatalf("没有种子时应返回空列表：%v，%v", list, err)
	}
	f.store.seeds = seeds(2, 1)
	list, err := f.service().List(spaceID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Number != 1 || list[0].SchemaVersion != 2 || list[1].Number != 2 ||
		list[1].MainCommit != strings.Repeat("a", 40) || list[1].Mode != string(seed.ModeMigrate) || list[1].DataDigest != fakeDigest {
		t.Fatalf("应按序号列出种子及标签：%+v", list)
	}
	if _, err := f.service().List("fedcba9876543210"); err == nil {
		t.Fatal("开发空间未登记时应报错")
	}
}
