package store

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	space "eucli-code-factory/internal/space/domain"
)

func TestServerDataRoundTrip(t *testing.T) {
	d := NewServerData(filepath.Join(t.TempDir(), "server"))

	if err := d.Migrate(); err != nil {
		t.Fatalf("未初始化时迁移应什么都不做：%v", err)
	}
	if _, err := d.LoadServerConfig(); !errors.Is(err, ErrNoServerConfig) {
		t.Fatalf("未初始化时应返回 ErrNoServerConfig，实际：%v", err)
	}
	if err := d.SaveServerConfig(ServerConfig{}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.LoadServerConfig(); err != nil {
		t.Fatalf("服务器配置读取失败：%v", err)
	}
	if err := d.Migrate(); err != nil {
		t.Fatalf("已是最新版本时迁移应为无操作：%v", err)
	}
	if _, err := os.Stat(filepath.Join(d.Dir(), "backups")); !os.IsNotExist(err) {
		t.Fatal("无需迁移时不应创建备份目录")
	}

	if list, err := d.LoadSpaces(); err != nil || len(list) != 0 {
		t.Fatalf("尚无登记时应返回空列表：%v, %v", list, err)
	}
	spaces := []space.Registration{
		{ID: "0123456789abcdef", Root: `E:\spaces\my-app-dev-space`},
		{ID: "fedcba9876543210", Root: `E:\repos\plain-repo`},
	}
	if err := d.SaveSpaces(spaces); err != nil {
		t.Fatal(err)
	}
	if got, err := d.LoadSpaces(); err != nil || !reflect.DeepEqual(got, spaces) {
		t.Fatalf("开发空间登记读回不一致：%+v, %v", got, err)
	}
}

func TestMigrateServerV1AndV2ToV3(t *testing.T) {
	t.Run("v1 (0.3.0 之前) 自动逐级迁移至 v3", func(t *testing.T) {
		d := NewServerData(t.TempDir())
		if err := os.WriteFile(d.configPath(), []byte("max-builds = 3\nround-delay = 30\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(d.spacesPath(), []byte(`[
  {"id": "0123456789abcdef", "root": "E:\\spaces\\a-dev-space", "ports": {"base": 20000}, "prs": []}
]`), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d.Dir(), "ports.json"), []byte(`[{"port":20000}]`), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d.Dir(), "feedback.json"), []byte(`{"next":1,"items":[]}`), 0o644); err != nil {
			t.Fatal(err)
		}

		if err := d.Migrate(); err != nil {
			t.Fatalf("v1 -> v3 迁移失败：%v", err)
		}
		if _, err := d.LoadServerConfig(); err != nil {
			t.Fatalf("迁移后应能严格读取 server.toml：%v", err)
		}
		rawCfg, _ := os.ReadFile(d.configPath())
		if !strings.Contains(string(rawCfg), "format = 3") || strings.Contains(string(rawCfg), "ports") || strings.Contains(string(rawCfg), "max-builds") {
			t.Fatalf("迁移后 server.toml 不干净：%s", rawCfg)
		}
		got, err := d.LoadSpaces()
		if err != nil {
			t.Fatalf("迁移后应能严格读取 spaces.json：%v", err)
		}
		want := []space.Registration{{ID: "0123456789abcdef", Root: `E:\spaces\a-dev-space`}}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("迁移后空间列表不对：got=%+v want=%+v", got, want)
		}
		for _, obsolete := range []string{"ports.json", "feedback.json"} {
			if _, err := os.Stat(filepath.Join(d.Dir(), obsolete)); !os.IsNotExist(err) {
				t.Fatalf("迁移后废弃文件 %s 应被清理", obsolete)
			}
			if _, err := os.Stat(filepath.Join(d.Dir(), "backups", "v1-to-v3", obsolete)); err != nil {
				t.Fatalf("迁移前备份应保留 %s：%v", obsolete, err)
			}
		}
		// 重复迁移必须幂等。
		if err := d.Migrate(); err != nil {
			t.Fatalf("重复迁移失败：%v", err)
		}
	})

	t.Run("v2 (0.5.1 现行格式含 [ports]) 自动迁移至 v3", func(t *testing.T) {
		d := NewServerData(t.TempDir())
		if err := os.WriteFile(d.configPath(), []byte("format = 2\n\n[ports]\nfrom = 20000\nto = 29999\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(d.spacesPath(), []byte(`[
  {"id": "aaaaaaaaaaaaaaaa", "root": "E:\\spaces\\one-dev-space"},
  {"id": "bbbbbbbbbbbbbbbb", "root": "E:\\repos\\two", "feedback": "legacy", "ports": []}
]`), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d.Dir(), "ports.json"), []byte(`[]`), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d.Dir(), "feedback.json"), []byte(`{}`), 0o644); err != nil {
			t.Fatal(err)
		}

		if err := d.Migrate(); err != nil {
			t.Fatalf("v2 -> v3 迁移失败：%v", err)
		}
		if _, err := d.LoadServerConfig(); err != nil {
			t.Fatalf("迁移后 LoadServerConfig 失败：%v", err)
		}
		got, err := d.LoadSpaces()
		if err != nil {
			t.Fatalf("迁移后 LoadSpaces 失败：%v", err)
		}
		if len(got) != 2 || got[0].ID != "aaaaaaaaaaaaaaaa" || got[1].ID != "bbbbbbbbbbbbbbbb" {
			t.Fatalf("迁移后已登记仓库应完整保留：%+v", got)
		}
		if _, err := os.Stat(filepath.Join(d.Dir(), "backups", "v2-to-v3", "server.toml")); err != nil {
			t.Fatalf("应生成 v2-to-v3 迁移前备份：%v", err)
		}
	})

	t.Run("更高版本数据拒绝降级", func(t *testing.T) {
		d := NewServerData(t.TempDir())
		if err := os.WriteFile(d.configPath(), []byte("format = 99\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := d.Migrate(); err == nil || !strings.Contains(err.Error(), "请升级") {
			t.Fatalf("更高版本应提示升级，实际：%v", err)
		}
	})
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
