package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// seedTimeout 是等待一轮（含种子更新）结束的上限。
const seedTimeout = 5 * time.Minute

// seedSchemaFile 是迷你应用读取 schema 版本的文件，位于工作树根。
const seedSchemaFile = "schema.txt"

// decodeArray 把 CLI 输出的 JSON 数组解析为对象列表。
func decodeArray(out string) ([]map[string]any, error) {
	var list []map[string]any
	err := json.Unmarshal([]byte(out), &list)
	return list, err
}

// seedList 返回开发空间的种子列表，按序号从小到大排列。
func (h *harness) seedList(root string) []map[string]any {
	h.t.Helper()
	code, out := h.cliRaw(root, "seed", "list")
	if code != 0 {
		h.t.Fatalf("seed list 失败（退出码 %d）：%s", code, out)
	}
	list, err := decodeArray(out)
	if err != nil {
		h.t.Fatalf("seed list 的输出不是 JSON 数组：%v\n%s", err, out)
	}
	return list
}

// seedUpdate 提交 seed update 作业并要求成功，返回更新结果。
func (h *harness) seedUpdate(root string) map[string]any {
	h.t.Helper()
	return h.succeeded(root, "seed", "update")
}

// seedRebuild 提交 seed rebuild 作业并要求成功，返回重铸结果。
func (h *harness) seedRebuild(root string) map[string]any {
	h.t.Helper()
	return h.succeeded(root, "seed", "rebuild")
}

// seedsDir 返回开发空间的种子目录（按 D14 推导，不经服务器）。
func seedsDir(root string) string { return filepath.Join(root, "shared", "seeds") }

// seedDir 返回第 number 号种子的目录。
func seedDir(root string, number int) string {
	return filepath.Join(seedsDir(root), strconv.Itoa(number))
}

// seedDataDir 返回第 number 号种子的数据目录。
func seedDataDir(root string, number int) string { return filepath.Join(seedDir(root, number), "data") }

// branchDataRoot 返回分支工作树对应的数据根（运行区 instance\，按布局推导）。
func branchDataRoot(root, branch string) string {
	task, topic, _ := strings.Cut(branch, "/")
	return filepath.Join(root, "runtime", task, topic, "instance")
}

// readDataFile 读取数据根中某个文件的内容并去掉首尾空白。
func readDataFile(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatalf("读取数据根 %s 中的 %s 失败：%v", dir, name, err)
	}
	return strings.TrimSpace(string(b))
}

// assertSeedCount 检查种子数量。
func assertSeedCount(t *testing.T, list []map[string]any, want int) {
	t.Helper()
	if len(list) != want {
		t.Fatalf("种子数量应为 %d，实际 %d：%v", want, len(list), list)
	}
}

// seedByNumber 在种子列表中找到指定序号的种子。
func seedByNumber(list []map[string]any, number int) map[string]any {
	for _, sd := range list {
		if sd["number"] == float64(number) {
			return sd
		}
	}
	return nil
}

// assertSeed 检查一份种子的序号、schema 版本与生成时的 main 提交；commit 为空时不检查 main 提交。
func assertSeed(t *testing.T, list []map[string]any, number, schema int, commit string) {
	t.Helper()
	sd := seedByNumber(list, number)
	if sd == nil {
		t.Fatalf("种子列表中没有第 %d 号种子：%v", number, list)
	}
	if sd["schemaVersion"] != float64(schema) {
		t.Fatalf("种子 %d 的 schema 版本应为 %d，实际 %v：%v", number, schema, sd["schemaVersion"], list)
	}
	if commit != "" && sd["mainCommit"] != commit {
		t.Fatalf("种子 %d 的生成 main 提交应为 %s，实际 %v：%v", number, commit, sd["mainCommit"], list)
	}
	if created, _ := sd["created"].(string); created == "" {
		t.Fatalf("种子 %d 应有生成时间：%v", number, sd)
	}
}

// assertSeedData 检查种子数据目录中某个文件的内容。
func assertSeedData(t *testing.T, dir, name, want string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatalf("读取 %s 中的 %s 失败：%v", dir, name, err)
	}
	if strings.TrimSpace(string(got)) != want {
		t.Fatalf("%s 中的 %s 应为 %q，实际 %q", dir, name, want, strings.TrimSpace(string(got)))
	}
}

// roundJob 立即执行一轮（D22：已有进行中的一轮时返回它），等它结束后返回作业结果。
func (h *harness) roundJob(root string) map[string]any {
	h.t.Helper()
	return h.succeeded(root, "queue", "run")
}

// assertSeedPart 检查一轮结果中的种子更新：成功时返回更新结果，失败时结束测试。
func assertSeedPart(t *testing.T, res map[string]any) map[string]any {
	t.Helper()
	part, _ := res["seed"].(map[string]any)
	if part == nil {
		t.Fatalf("main 前进后应更新种子：%v", res)
	}
	if failure, _ := part["failure"].(string); failure != "" {
		t.Fatalf("种子更新不应失败：%v", res)
	}
	result, _ := part["result"].(map[string]any)
	if result == nil {
		t.Fatalf("种子更新应给出结果：%v", res)
	}
	return result
}

// TestSeedGenerateAndReuse 覆盖种子的生成、重复更新与自测时的选用：
// 源仓库 schema 为 1，手动更新生成 1 号种子；再次更新报告已是最新，不产生新种子；
// schema 1 的分支自测时数据来自 1 号种子。
func TestSeedGenerateAndReuse(t *testing.T) {
	h := newHarness(t, roundDelaySeconds)
	root, src := h.newSpace("seedgen", map[string]string{seedSchemaFile: "1\n"})
	mainCommit := gitOut(t, src, "rev-parse", "HEAD")

	// 还没有种子。
	assertSeedCount(t, h.seedList(root), 0)

	// 手动更新生成 1 号种子：schema 1，生成时的 main 提交就是源码仓库当前提交。
	first := h.seedUpdate(root)
	if first["applicable"] != true || first["upToDate"] != false {
		t.Fatalf("首次更新应生成种子：%v", first)
	}
	created, _ := first["seed"].(map[string]any)
	if created == nil || created["number"] != float64(1) || created["schemaVersion"] != float64(1) ||
		created["mainCommit"] != mainCommit {
		t.Fatalf("首次更新的结果应为 1 号种子、schema 1、main %s：%v", mainCommit, first)
	}

	// 1 号种子的数据目录是 main 迁移后的数据根快照：空数据迁移到 1。
	dir := seedDataDir(root, 1)
	assertSeedData(t, dir, seedSchemaFile, "1")
	assertSeedData(t, dir, "origin.txt", "empty")
	assertSeedData(t, dir, "migrations.txt", "migrate to 1")
	if _, err := os.Stat(filepath.Join(dir, "data-v1.txt")); err != nil {
		t.Fatalf("种子里应有一次迁移的产物：%v", err)
	}
	// 标签写在 seed.toml 中。
	label, err := os.ReadFile(filepath.Join(seedDir(root, 1), "seed.toml"))
	if err != nil {
		t.Fatalf("读取 1 号种子的标签失败：%v", err)
	}
	for _, want := range []string{"schema-version = 1", "main-commit = ", mainCommit} {
		if !strings.Contains(string(label), want) {
			t.Fatalf("1 号种子的标签应包含 %q，实际：\n%s", want, label)
		}
	}

	list := h.seedList(root)
	assertSeedCount(t, list, 1)
	assertSeed(t, list, 1, 1, mainCommit)

	// 再执行一次：已是最新，不产生新种子。
	again := h.seedUpdate(root)
	if again["applicable"] != true || again["upToDate"] != true {
		t.Fatalf("再次更新应报告已是最新：%v", again)
	}
	if _, has := again["seed"]; has {
		t.Fatalf("已是最新时不应生成种子：%v", again)
	}
	if skipped, _ := again["skipped"].(string); !strings.Contains(skipped, "不低于") {
		t.Fatalf("已是最新时应说明原因：%v", again)
	}
	assertSeedCount(t, h.seedList(root), 1)

	// schema 1 的分支自测：构建产物为 schema 1，选用 1 号种子，实例从种子的数据（版本 1）开始。
	name := "001-seed/from-one"
	wt := h.openBranch(root, name)
	h.commitFile(wt, "expect-start.txt", "seed 1\n")
	h.verify(wt)
	data := branchDataRoot(root, name)
	if got := readDataFile(t, data, "started-from.txt"); got != "seed" {
		t.Fatalf("实例数据应来自种子，实际 %q", got)
	}
	if got := readDataFile(t, data, "started-version.txt"); got != "1" {
		t.Fatalf("实例数据的初始版本应为 1（1 号种子），实际 %q", got)
	}
	if got := readDataFile(t, data, seedSchemaFile); got != "1" {
		t.Fatalf("自测后数据版本应为 1，实际 %q", got)
	}
}

// TestSeedUpdatedAfterMainAdvances 覆盖 D16 与按版本选用：分支把 schema 改为 2，自测时用 1 号种子并在启动时
// 迁移到 2，进入 main 后生成了 2 号种子；main 前进之前开出的、仍为 schema 1 的分支再次自测时仍选用 1 号种子。
func TestSeedUpdatedAfterMainAdvances(t *testing.T) {
	h := newHarness(t, roundDelaySeconds)
	root, src := h.newSpace("seedbump", map[string]string{seedSchemaFile: "1\n"})

	// 先生成 1 号种子。
	h.seedUpdate(root)
	list := h.seedList(root)
	assertSeedCount(t, list, 1)
	assertSeed(t, list, 1, 1, "")

	// main 前进之前就开出一个仍是 schema 1 的分支，只加一个文件。
	name1 := "001-seed/keep-one"
	wt1 := h.openBranch(root, name1)
	h.commitFile(wt1, "keep.txt", "keep\n")

	// 另一个分支把 schema 升到 2；自测时构建产物是 schema 2，选用 1 号种子并在启动时迁移到 2。
	name2 := "001-seed/bump-two"
	wt2 := h.openBranch(root, name2)
	h.commitFile(wt2, seedSchemaFile, "2\n")
	h.verify(wt2)
	data2 := branchDataRoot(root, name2)
	if got := readDataFile(t, data2, "started-from.txt"); got != "seed" {
		t.Fatalf("schema 2 的分支自测应使用种子，实际来源 %q", got)
	}
	if got := readDataFile(t, data2, "started-version.txt"); got != "1" {
		t.Fatalf("schema 2 的分支应选用 1 号种子，初始数据版本应为 1，实际 %q", got)
	}
	if got := readDataFile(t, data2, seedSchemaFile); got != "2" {
		t.Fatalf("自测后数据版本应迁移到 2，实际 %q", got)
	}
	if got := readDataFile(t, data2, "migrations.txt"); got != "migrate to 1\nmigrate to 2" {
		t.Fatalf("迁移记录应为 1 到 2，实际 %q", got)
	}

	// schema 2 的分支排队；这一轮把 main 推到 schema 2，并在同一作业内更新种子。
	h.queued(wt2)
	res := h.roundJob(root)
	round, _ := res["round"].(map[string]any)
	if round == nil {
		t.Fatalf("执行一轮应给出轮次记录：%v", res)
	}
	assertMerged(t, round, name2)
	mainAfter, _ := round["mainAfter"].(string)
	updated := assertSeedPart(t, res)
	if updated["upToDate"] != false {
		t.Fatalf("main 前进后应生成新种子：%v", res)
	}
	created, _ := updated["seed"].(map[string]any)
	if created == nil || created["number"] != float64(2) || created["schemaVersion"] != float64(2) ||
		created["mainCommit"] != mainAfter {
		t.Fatalf("应生成 2 号种子（schema 2，生成 main %s）：%v", mainAfter, res)
	}

	// seed list 有两个种子：1 号 schema 1，2 号 schema 2 且生成 main 是本轮结束时的 main。
	list = h.seedList(root)
	assertSeedCount(t, list, 2)
	assertSeed(t, list, 1, 1, "")
	assertSeed(t, list, 2, 2, mainAfter)

	// 2 号种子是 1 号种子迁移来的：数据谱系的起点仍是 empty，迁移记录从 1 到 2。
	second := seedDataDir(root, 2)
	assertSeedData(t, second, seedSchemaFile, "2")
	assertSeedData(t, second, "origin.txt", "empty")
	assertSeedData(t, second, "migrations.txt", "migrate to 1\nmigrate to 2")

	// main 前进之前开出的 schema 1 分支再次自测：2 号种子的 schema 高于它，必须选用 1 号种子。
	h.verify(wt1)
	data1 := branchDataRoot(root, name1)
	if got := readDataFile(t, data1, "started-from.txt"); got != "seed" {
		t.Fatalf("schema 1 的分支自测应使用种子，实际来源 %q", got)
	}
	if got := readDataFile(t, data1, "started-version.txt"); got != "1" {
		t.Fatalf("schema 1 的分支必须选用 1 号种子（2 号的 schema 更高），初始数据版本应为 1，实际 %q", got)
	}
	if got := readDataFile(t, data1, seedSchemaFile); got != "1" {
		t.Fatalf("schema 1 的分支不需要迁移，数据版本应为 1，实际 %q", got)
	}

	// 这个分支照常可以进入 main；这一轮的应用版本仍是 2，不高于最新种子的 2，因此不生成新种子。
	h.queued(wt1)
	res = h.roundJob(root)
	round, _ = res["round"].(map[string]any)
	if round == nil {
		t.Fatalf("执行第二轮应给出轮次记录：%v", res)
	}
	assertMerged(t, round, name1)
	if _, err := os.Stat(filepath.Join(src, "keep.txt")); err != nil {
		t.Fatalf("main 中应有该分支的 keep.txt：%v", err)
	}
	updated = assertSeedPart(t, res)
	if updated["upToDate"] != true {
		t.Fatalf("应用版本不高于最新种子时应报告已是最新：%v", res)
	}
	if _, has := updated["seed"]; has {
		t.Fatalf("应用版本不高于最新种子时不应生成种子：%v", res)
	}
	assertSeedCount(t, h.seedList(root), 2)
}

// TestSeedSelectionByVersion 覆盖 D15 的选用规则：没有种子时数据根为空（从空数据开始）；
// 有 schema 1 的种子时 schema 2 的应用选用它并在启动时迁移；有 schema 2 的种子后 schema 2 的应用选用 2 号，
// 而 schema 1 的分支仍选用 1 号。
func TestSeedSelectionByVersion(t *testing.T) {
	h := newHarness(t, roundDelaySeconds)
	root, src := h.newSpace("seedselect", map[string]string{seedSchemaFile: "2\n"})

	// 没有种子：一张 schema 2 的分支自测时数据根为空。
	name := "001-seed/no-seed"
	wt := h.openBranch(root, name)
	h.commitFile(wt, "expect-start.txt", "empty none\n")
	h.verify(wt)
	data := branchDataRoot(root, name)
	if got := readDataFile(t, data, "started-from.txt"); got != "empty" {
		t.Fatalf("没有种子时应从空数据开始，实际来源 %q", got)
	}
	if got := readDataFile(t, data, "started-version.txt"); got != "none" {
		t.Fatalf("没有种子时启动前不应有数据版本，实际 %q", got)
	}
	if got := readDataFile(t, data, seedSchemaFile); got != "2" {
		t.Fatalf("从空数据开始时应迁移到应用版本 2，实际 %q", got)
	}
	h.succeeded(root, "branch", "retire", name)

	// 造出 schema 1 的种子：把 main 的 schema 改成 1 后更新。
	h.commitFile(src, seedSchemaFile, "1\n")
	if sd, _ := h.seedUpdate(root)["seed"].(map[string]any); sd == nil || sd["schemaVersion"] != float64(1) {
		t.Fatalf("应生成 schema 1 的种子：%v", h.seedList(root))
	}
	// 把 main 改回 2，让后面的分支是 schema 2 的应用。
	h.commitFile(src, seedSchemaFile, "2\n")

	// schema 2 的应用：只有 schema 1 的种子，选它并在启动时迁移到 2。
	name = "001-seed/from-one"
	wt = h.openBranch(root, name)
	h.commitFile(wt, "expect-start.txt", "seed 1\n")
	h.verify(wt)

	// 更新出 schema 2 的种子。
	if sd, _ := h.seedUpdate(root)["seed"].(map[string]any); sd == nil || sd["schemaVersion"] != float64(2) {
		t.Fatalf("应生成 schema 2 的种子：%v", h.seedList(root))
	}
	list := h.seedList(root)
	assertSeedCount(t, list, 2)
	assertSeed(t, list, 1, 1, "")
	assertSeed(t, list, 2, 2, "")

	// schema 2 的应用现在选用 2 号种子：启动前数据版本就是 2。
	name = "001-seed/from-two"
	wt = h.openBranch(root, name)
	h.commitFile(wt, "expect-start.txt", "seed 2\n")
	h.verify(wt)
	data = branchDataRoot(root, name)
	if got := readDataFile(t, data, "started-version.txt"); got != "2" {
		t.Fatalf("schema 2 的应用应选用 2 号种子，初始数据版本应为 2，实际 %q", got)
	}

	// schema 1 的分支仍选用 1 号种子（2 号的 schema 高于它）。
	name = "001-seed/back-to-one"
	wt = h.openBranch(root, name)
	h.commitFile(wt, seedSchemaFile, "1\n")
	h.commitFile(wt, "expect-start.txt", "seed 1\n")
	h.verify(wt)
	data = branchDataRoot(root, name)
	if got := readDataFile(t, data, "started-version.txt"); got != "1" {
		t.Fatalf("schema 1 的分支应选用 1 号种子，初始数据版本应为 1，实际 %q", got)
	}
}

// TestSeedNewerDataDetected 覆盖“数据比应用新”的检测：用合法指纹的 schema 2 种子（把标签 schema 改为 1 以模拟选错种子），
// 仍为 schema 1 的分支自测会因数据比应用新而失败。
func TestSeedNewerDataDetected(t *testing.T) {
	h := newHarness(t, roundDelaySeconds)
	root, _ := h.newSpace("seednewer", map[string]string{seedSchemaFile: "2\n"})

	// 先生成合法的 schema 2 种子（指纹与 data\ 匹配），再把标签中的 schema-version 改写成 1，让 schema 1 的分支选中它。
	h.seedUpdate(root)
	assertSeedCount(t, h.seedList(root), 1)
	labelPath := filepath.Join(seedDir(root, 1), "seed.toml")
	raw, err := os.ReadFile(labelPath)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, labelPath, strings.Replace(string(raw), "schema-version = 2", "schema-version = 1", 1))

	name := "001-seed/newer"
	wt := h.openBranch(root, name)
	h.commitFile(wt, seedSchemaFile, "1\n")
	j := h.job(wt, "verify")
	if j["state"] != "failed" {
		t.Fatalf("数据比应用新时自测应当失败：%v", j)
	}
	if reason, _ := j["reason"].(string); !strings.Contains(reason, "数据比应用新") {
		t.Fatalf("失败原因应说明数据比应用新，实际：%s", reason)
	}
}

// TestSeedBaselineScriptCalibrationAndUpdate 覆盖基线数据脚本（contract = 2）：
// 1) 首次 seed update 通过产品 HTTP 接口生成基线数据并记录 seedVersion 与 mode=migrate；
// 2) 未修改基线脚本的分支自测直接复用种子，不重跑 seed；
// 3) 修改基线脚本（schema 不变）的分支自测时先行校准并通过测试，进入 main 后自动产出新版种子。
func TestSeedBaselineScriptCalibrationAndUpdate(t *testing.T) {
	h := newHarness(t, roundDelaySeconds)
	root, _ := h.newSpace("seedscript", map[string]string{
		seedSchemaFile:  "1\n",
		"seed-spec.txt": "v1\nuser=alice\n",
	})

	first := h.seedUpdate(root)
	sd1, _ := first["seed"].(map[string]any)
	if sd1 == nil || sd1["number"] != float64(1) || sd1["seedVersion"] != "v1" || sd1["mode"] != "migrate" || sd1["dataDigest"] == "" {
		t.Fatalf("1 号种子应记录 seedVersion=v1、mode=migrate 与指纹：%v", first)
	}
	assertSeedData(t, seedDataDir(root, 1), "seed-runs.txt", "v1")

	// 再次更新：schema 与 seedVersion 都未变化，应跳过。
	if again := h.seedUpdate(root); again["upToDate"] != true {
		t.Fatalf("schema 与 seedVersion 均未变化时应跳过：%v", again)
	}

	// 未改基线脚本的分支自测：复用 1 号种子，不再额外运行 seed（seed-runs.txt 仍只有 1 号种子里的一行 v1）。
	wtSame := h.openBranch(root, "001-seed/same")
	h.commitFile(wtSame, "note.txt", "same\n")
	h.verify(wtSame)
	if got := readDataFile(t, branchDataRoot(root, "001-seed/same"), "seed-runs.txt"); got != "v1" {
		t.Fatalf("基线脚本未变化时自测不应重复运行 seed，实际 seed-runs.txt = %q", got)
	}

	// 另一分支只升级基线脚本到 v2（schema 仍为 1）：自测应先校准基线数据，使 test 能读到新键值；
	// 合入 main 后，虽然 schema 未变，服务器仍应自动生成 2 号种子。
	nameB := "001-seed/enrich"
	wtB := h.openBranch(root, nameB)
	h.commitFile(wtB, "seed-spec.txt", "v2\nuser=alice-v2\nitem=book\n")
	h.verify(wtB)
	if got := readDataFile(t, branchDataRoot(root, nameB), "seed-runs.txt"); got != "v1\nv2" {
		t.Fatalf("基线脚本变化时分支自测应执行校准，实际 seed-runs.txt = %q", got)
	}

	h.queued(wtB)
	res := h.roundJob(root)
	updated := assertSeedPart(t, res)
	sd2, _ := updated["seed"].(map[string]any)
	if sd2 == nil || sd2["number"] != float64(2) || sd2["schemaVersion"] != float64(1) ||
		sd2["seedVersion"] != "v2" || sd2["mode"] != "migrate" {
		t.Fatalf("基线脚本变化合入 main 后应自动生成 2 号种子（schema 1，seedVersion v2）：%v", res)
	}
	rawBase := readDataFile(t, seedDataDir(root, 2), "baseline.json")
	if !strings.Contains(rawBase, `"user":"alice-v2"`) || !strings.Contains(rawBase, `"item":"book"`) {
		t.Fatalf("2 号种子应包含校准后的全部基线数据，实际：%s", rawBase)
	}
}

// TestSeedTamperDetectionAndRebuild 覆盖外部篡改拦截与从零重铸：
// 手改 1 号种子数据后，分支自测与常规更新均因指纹不匹配而拒绝继续；
// 执行 eucli-cf seed rebuild 从空数据根重铸出 2 号种子（mode=rebuild）后，自测恢复通过。
func TestSeedTamperDetectionAndRebuild(t *testing.T) {
	h := newHarness(t, roundDelaySeconds)
	root, src := h.newSpace("seedrebuild", map[string]string{
		seedSchemaFile:  "1\n",
		"seed-spec.txt": "v1\nuser=alice\n",
	})

	h.seedUpdate(root)
	assertSeedCount(t, h.seedList(root), 1)

	// 外部篡改 1 号种子的数据目录。
	writeFile(t, filepath.Join(seedDataDir(root, 1), "baseline.json"), `{"user":"corrupted"}`)

	// 分支自测必须被指纹校验拦截。
	wt := h.openBranch(root, "001-seed/check")
	h.commitFile(wt, "plain.txt", "ok\n")
	j := h.job(wt, "verify")
	if j["state"] != "failed" {
		t.Fatalf("种子被篡改后自测应当失败：%v", j)
	}
	if reason, _ := j["reason"].(string); !strings.Contains(reason, "指纹不匹配") || !strings.Contains(reason, "rebuild") {
		t.Fatalf("失败原因应指出指纹不匹配并提示 rebuild，实际：%s", reason)
	}

	// main 升级 schema 后，常规 seed update 也必须拒绝沿用损坏的 1 号种子。
	h.commitFile(src, seedSchemaFile, "2\n")
	uj := h.job(root, "seed", "update")
	if uj["state"] != "failed" {
		t.Fatalf("旧种子被篡改时常规更新不应沿用它：%v", uj)
	}
	if reason, _ := uj["reason"].(string); !strings.Contains(reason, "指纹不匹配") {
		t.Fatalf("常规更新失败原因应指出指纹不匹配，实际：%s", reason)
	}

	// 改回 schema 1 并执行从零重铸：跳过损坏的 1 号种子，从空数据根重铸出干净的 2 号种子。
	h.commitFile(src, seedSchemaFile, "1\n")
	rb := h.seedRebuild(root)
	sd2, _ := rb["seed"].(map[string]any)
	if sd2 == nil || sd2["number"] != float64(2) || sd2["mode"] != "rebuild" || sd2["seedVersion"] != "v1" {
		t.Fatalf("重铸应生成 mode=rebuild 的 2 号种子：%v", rb)
	}
	rawBase := readDataFile(t, seedDataDir(root, 2), "baseline.json")
	if !strings.Contains(rawBase, `"user":"alice"`) {
		t.Fatalf("重铸后的 2 号种子应重新生成干净基线数据，实际：%s", rawBase)
	}

	// 分支自测现在自动选用最新的干净 2 号种子并通过。
	h.verify(wt)
}

// TestSeedNotApplicable 覆盖不适用：没有 schema.txt 的仓库不使用种子，手动更新说明不适用、不生成种子，
// 自测时不往数据根复制数据，行为与加入种子之前相同。
func TestSeedNotApplicable(t *testing.T) {
	h := newHarness(t, roundDelaySeconds)
	root, _ := h.newSpace("seednone", nil)

	res := h.seedUpdate(root)
	if res["applicable"] != false {
		t.Fatalf("没有 schema 时更新应报告不适用：%v", res)
	}
	if skipped, _ := res["skipped"].(string); !strings.Contains(skipped, "not-applicable") {
		t.Fatalf("不适用时应说明原因：%v", res)
	}
	if _, has := res["seed"]; has {
		t.Fatalf("不适用时不应生成种子：%v", res)
	}
	assertSeedCount(t, h.seedList(root), 0)

	// 自测照常通过；数据根中没有 schema 相关文件。
	name := "001-seed/no-schema"
	wt := h.openBranch(root, name)
	h.commitFile(wt, "plain.txt", "plain\n")
	h.verify(wt)
	data := branchDataRoot(root, name)
	for _, file := range []string{seedSchemaFile, "origin.txt", "started-from.txt", "started-version.txt"} {
		if _, err := os.Stat(filepath.Join(data, file)); !os.IsNotExist(err) {
			t.Fatalf("没有 schema 时数据根中不应有 %s：%v", file, err)
		}
	}
}
