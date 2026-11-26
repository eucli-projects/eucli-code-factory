package store

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	branch "eucli-code-factory/internal/branch/domain"
	job "eucli-code-factory/internal/job/domain"
	space "eucli-code-factory/internal/space/domain"
)

func TestConfigRoundTripAndStrictness(t *testing.T) {
	root := t.TempDir()
	files := SpaceFiles{}
	c, err := space.NewConfig("0123456789abcdef", "my-app", "master")
	if err != nil {
		t.Fatal(err)
	}
	if err := files.SaveConfig(root, c); err != nil {
		t.Fatal(err)
	}
	got, err := files.LoadConfig(root)
	if err != nil || got != c {
		t.Fatalf("读回的配置不一致：%+v，%v", got, err)
	}

	path := configPath(root)
	data, _ := os.ReadFile(path)
	if err := os.WriteFile(path, append(data, []byte("\nport = 1\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := files.LoadConfig(root); err == nil || !strings.Contains(err.Error(), "无法识别") {
		t.Fatalf("未知配置项应当报错，实际：%v", err)
	}

	if err := os.WriteFile(path, []byte("id = \"0123456789abcdef\"\nrepo = \"my-app\"\nmain-branch = \"main\"\n[ports]\nbase = 10\nstep = 10\nslots = 100\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var ce *space.ConfigError
	if _, err := files.LoadConfig(root); !errors.As(err, &ce) {
		t.Fatalf("不合法的取值应返回 *ConfigError，实际：%v", err)
	}
}

func TestRegistryRoundTrip(t *testing.T) {
	root := t.TempDir()
	files := SpaceFiles{}
	r := branch.NewRegistry()
	if err := files.SaveRegistry(root, r); err != nil {
		t.Fatal(err)
	}
	if got, err := files.LoadRegistry(root); err != nil || len(got.Entries()) != 0 {
		t.Fatalf("空登记表读回不对：%v", err)
	}

	n, _ := branch.ParseName("012-sync-engine/storage")
	if _, err := r.Open(n, space.DefaultPorts()); err != nil {
		t.Fatal(err)
	}
	rec := branch.VerifyRecord{Commit: strings.Repeat("a", 40), Result: branch.VerifyFailed, Reason: "test 失败",
		Time: time.Date(2026, 11, 19, 21, 30, 0, 0, time.UTC)}
	if err := r.RecordVerify(n, rec); err != nil {
		t.Fatal(err)
	}
	if err := files.SaveRegistry(root, r); err != nil {
		t.Fatal(err)
	}
	got, err := files.LoadRegistry(root)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.State(), r.State()) {
		t.Fatalf("读回的登记表不一致：\n%+v\n%+v", got.State(), r.State())
	}
}

func TestServerData(t *testing.T) {
	d := NewServerData(filepath.Join(t.TempDir(), "server"))

	if _, err := d.LoadServerConfig(); !errors.Is(err, ErrNoServerConfig) {
		t.Fatalf("未初始化时应返回 ErrNoServerConfig，实际：%v", err)
	}
	cfg := ServerConfig{MaxBuilds: 2, RoundDelay: 30}
	if err := d.SaveServerConfig(cfg); err != nil {
		t.Fatal(err)
	}
	// 已废弃的 round-delay 不再写入，读回时为零值。
	if got, err := d.LoadServerConfig(); err != nil || got != (ServerConfig{MaxBuilds: 2}) {
		t.Fatalf("服务器配置读回不一致：%+v，%v", got, err)
	}
	raw, err := os.ReadFile(d.configPath())
	if err != nil || strings.Contains(string(raw), "round-delay") {
		t.Fatalf("写入时不应输出 round-delay：%q，%v", raw, err)
	}

	// 旧版 server.toml 的 round-delay 仍能宽容读取，不报错。
	if err := os.WriteFile(d.configPath(), []byte("max-builds = 3\nround-delay = 30\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := d.LoadServerConfig(); err != nil || got != (ServerConfig{MaxBuilds: 3, RoundDelay: 30}) {
		t.Fatalf("旧配置应能宽容读取：%+v，%v", got, err)
	}

	if list, err := d.LoadSpaces(); err != nil || len(list) != 0 {
		t.Fatalf("尚无登记时应返回空列表：%v，%v", list, err)
	}
	spaces := []space.Registration{{ID: "0123456789abcdef", Root: `E:\spaces\my-app-dev-space`}}
	if err := d.SaveSpaces(spaces); err != nil {
		t.Fatal(err)
	}
	if got, err := d.LoadSpaces(); err != nil || !reflect.DeepEqual(got, spaces) {
		t.Fatalf("开发空间登记读回不一致：%+v，%v", got, err)
	}

	now := time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)
	jobs := []job.Job{job.New("j-000000000001", job.KindVerify, "0123456789abcdef", "012-a/x", now)}
	if err := d.SaveJobs(jobs); err != nil {
		t.Fatal(err)
	}
	if got, err := d.LoadJobs(); err != nil || !reflect.DeepEqual(got, jobs) {
		t.Fatalf("作业记录读回不一致：%+v，%v", got, err)
	}
}

func TestDirs(t *testing.T) {
	base := t.TempDir()
	d := Dirs{}
	p := filepath.Join(base, "a", "b")
	if err := d.Ensure(p); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p, "f"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := d.Reset(p); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(p); len(entries) != 0 {
		t.Fatal("Reset 后目录应为空")
	}
	if err := d.RemoveIfEmpty(filepath.Join(base, "a")); err != nil {
		t.Fatal(err)
	}
	if ok, _ := d.Exists(filepath.Join(base, "a")); !ok {
		t.Fatal("非空目录不应被删除")
	}
	if err := d.Remove(filepath.Join(base, "a")); err != nil {
		t.Fatal(err)
	}
	if ok, _ := d.Exists(filepath.Join(base, "a")); ok {
		t.Fatal("Remove 后目录应不存在")
	}
	if err := d.Remove(filepath.Join(base, "missing")); err != nil {
		t.Fatalf("删除不存在的目录不应报错：%v", err)
	}
}
