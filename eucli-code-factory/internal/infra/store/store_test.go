package store

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	branch "eucli-code-factory/internal/branch/domain"
	port "eucli-code-factory/internal/port/domain"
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
	if err := files.Migrate(root); err != nil {
		t.Fatalf("已是当前格式时迁移应什么都不做：%v", err)
	}

	path := configPath(root)
	data, _ := os.ReadFile(path)
	if err := os.WriteFile(path, append(data, []byte("\nport = 1\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := files.LoadConfig(root); err == nil || !strings.Contains(err.Error(), "无法识别") {
		t.Fatalf("未知配置项应当报错，实际：%v", err)
	}

	if err := os.WriteFile(path, []byte("format = 2\nid = \"bad\"\nrepo = \"my-app\"\nmain-branch = \"main\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var ce *space.ConfigError
	if _, err := files.LoadConfig(root); !errors.As(err, &ce) {
		t.Fatalf("不合法的取值应返回 *ConfigError，实际：%v", err)
	}

	if err := os.WriteFile(path, []byte("id = \"0123456789abcdef\"\nrepo = \"my-app\"\nmain-branch = \"main\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := files.LoadConfig(root); err == nil || !strings.Contains(err.Error(), "格式版本") {
		t.Fatalf("未迁移的配置应拒绝读取，实际：%v", err)
	}
}

func TestRegistryRoundTrip(t *testing.T) {
	root := t.TempDir()
	files := SpaceFiles{}
	r := branch.NewRegistry()
	if err := files.SaveRegistry(root, r); err != nil {
		t.Fatal(err)
	}
	if got, err := files.LoadRegistry(root); err != nil || len(got.Names()) != 0 {
		t.Fatalf("空登记表读回不对：%v", err)
	}
	n, _ := branch.ParseName("012-sync-engine/storage")
	if err := r.Open(n); err != nil {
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

// 0.3.0 之前的开发空间：配置带 [ports]、没有 format；登记表带槽位、自测记录与调试实例标记。
func TestMigrateSpaceV1(t *testing.T) {
	root := t.TempDir()
	write := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(configPath(root), "id = '0123456789abcdef'\nrepo = 'my-app'\nmain-branch = 'master'\n\n[ports]\nbase = 29000\nstep = 10\nslots = 100\n")
	write(registryPath(root), `{
  "ports": {"base": 29000, "step": 10, "slots": 100},
  "branches": [
    {"name": "012-a/x", "slot": 1, "verifies": [{"commit": "`+strings.Repeat("a", 40)+`", "result": "passed", "time": "2026-11-19T00:00:00Z"}], "debugRunning": true}
  ]
}`)
	files := SpaceFiles{}
	if err := files.Migrate(root); err != nil {
		t.Fatal(err)
	}
	cfg, err := files.LoadConfig(root)
	if err != nil {
		t.Fatalf("迁移后应能严格读取配置：%v", err)
	}
	if cfg.ID != "0123456789abcdef" || cfg.Repo != "my-app" || cfg.MainBranch != "master" {
		t.Fatalf("迁移应保留原有配置：%+v", cfg)
	}
	reg, err := files.LoadRegistry(root)
	if err != nil {
		t.Fatalf("迁移后应能严格读取登记表：%v", err)
	}
	if got := reg.State().Branches; !reflect.DeepEqual(got, []string{"012-a/x"}) {
		t.Fatalf("迁移应保留分支：%v", got)
	}
	raw, _ := os.ReadFile(configPath(root))
	if !strings.Contains(string(raw), "format = 2") || strings.Contains(string(raw), "ports") {
		t.Fatalf("迁移后的配置应写入版本号并去掉端口段：%s", raw)
	}
	if err := files.Migrate(root); err != nil {
		t.Fatalf("重复迁移应什么都不做：%v", err)
	}
}

func TestMigrateRejectsNewerFormat(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(configPath(root)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath(root), []byte("format = 99\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := (SpaceFiles{}).Migrate(root); err == nil || !strings.Contains(err.Error(), "请升级") {
		t.Fatalf("更新版本写入的数据应提示升级，实际：%v", err)
	}
}

func TestServerData(t *testing.T) {
	d := NewServerData(filepath.Join(t.TempDir(), "server"))

	if err := d.Migrate(); err != nil {
		t.Fatalf("未初始化时迁移应什么都不做：%v", err)
	}
	if _, err := d.LoadServerConfig(); !errors.Is(err, ErrNoServerConfig) {
		t.Fatalf("未初始化时应返回 ErrNoServerConfig，实际：%v", err)
	}
	cfg := ServerConfig{Ports: port.Range{From: 30000, To: 30099}}
	if err := d.SaveServerConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if got, err := d.LoadServerConfig(); err != nil || got != cfg {
		t.Fatalf("服务器配置读回不一致：%+v，%v", got, err)
	}
	if err := d.SaveServerConfig(ServerConfig{Ports: port.Range{From: 1, To: 2}}); err == nil {
		t.Fatal("不合法的端口范围不应写入")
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

	tb, err := d.LoadPorts()
	if err != nil || len(tb.State()) != 0 {
		t.Fatalf("尚无端口记录时应返回空表：%v", err)
	}
	if _, err := tb.Ensure(port.Owner{Space: "0123456789abcdef", Branch: "012-a/x"}, []string{"web", "api"},
		cfg.Ports, func(int) bool { return true }); err != nil {
		t.Fatal(err)
	}
	if err := d.SavePorts(tb); err != nil {
		t.Fatal(err)
	}
	if got, err := d.LoadPorts(); err != nil || !reflect.DeepEqual(got.State(), tb.State()) {
		t.Fatalf("端口分配表读回不一致：%+v，%v", got, err)
	}
}

// 0.3.0 之前的 server.toml：只有 max-builds 与已废弃的 round-delay。
func TestMigrateServerV1(t *testing.T) {
	d := NewServerData(t.TempDir())
	if err := os.WriteFile(d.configPath(), []byte("max-builds = 3\nround-delay = 30\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := d.Migrate(); err != nil {
		t.Fatal(err)
	}
	got, err := d.LoadServerConfig()
	if err != nil {
		t.Fatalf("迁移后应能严格读取：%v", err)
	}
	if got.Ports != port.DefaultRange() {
		t.Fatalf("迁移应补上缺省端口范围：%+v", got)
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
