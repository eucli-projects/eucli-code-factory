package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMigrateLegacyConfigCopiesWhenCurrentMissing(t *testing.T) {
	base := t.TempDir()
	currentPath, legacyPath := defaultConfigPathsIn(base)
	if err := saveConfig(legacyPath, ClientConfig{
		Server: "http://127.0.0.1:9371",
		Key:    "legacy-secret-key",
	}); err != nil {
		t.Fatalf("写入旧配置失败：%v", err)
	}

	migrated, err := migrateLegacyConfig(currentPath, legacyPath)
	if err != nil {
		t.Fatalf("迁移旧配置失败：%v", err)
	}
	if !migrated {
		t.Fatal("预期应触发迁移，实际未迁移")
	}

	got, err := loadConfig(currentPath)
	if err != nil {
		t.Fatalf("读取迁移后新配置失败：%v", err)
	}
	if got.Server != "http://127.0.0.1:9371" || got.Key != "legacy-secret-key" {
		t.Fatalf("迁移内容不一致：%+v", got)
	}
	if _, err := os.Stat(legacyPath); err != nil {
		t.Fatalf("迁移不得删除旧配置文件：%v", err)
	}

	// 二次执行必须幂等，不再重复迁移。
	again, err := migrateLegacyConfig(currentPath, legacyPath)
	if err != nil {
		t.Fatalf("二次执行失败：%v", err)
	}
	if again {
		t.Fatal("新配置已存在时不得重复迁移")
	}
}

func TestMigrateLegacyConfigDoesNotOverwriteExistingCurrent(t *testing.T) {
	base := t.TempDir()
	currentPath, legacyPath := defaultConfigPathsIn(base)
	if err := saveConfig(legacyPath, ClientConfig{Server: "http://127.0.0.1:9371", Key: "old-key"}); err != nil {
		t.Fatal(err)
	}
	if err := saveConfig(currentPath, ClientConfig{Server: "http://127.0.0.1:9999", Key: "new-key"}); err != nil {
		t.Fatal(err)
	}

	migrated, err := migrateLegacyConfig(currentPath, legacyPath)
	if err != nil {
		t.Fatalf("不应报错：%v", err)
	}
	if migrated {
		t.Fatal("新配置已存在时不得覆盖迁移")
	}
	got, err := loadConfig(currentPath)
	if err != nil {
		t.Fatal(err)
	}
	if got.Server != "http://127.0.0.1:9999" || got.Key != "new-key" {
		t.Fatalf("已有新配置被意外篡改：%+v", got)
	}
}

func TestMigrateLegacyConfigFailsFastOnCorruptedLegacy(t *testing.T) {
	base := t.TempDir()
	currentPath, legacyPath := defaultConfigPathsIn(base)
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacyPath, []byte("server = [broken\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := migrateLegacyConfig(currentPath, legacyPath); err == nil {
		t.Fatal("损坏的旧配置文件必须快速失败，不能静默忽略")
	}
	if _, err := os.Stat(currentPath); err == nil {
		t.Fatal("迁移失败时不得写出半成品新配置文件")
	}
}

func TestExplicitConfigFlagSkipsLegacyMigration(t *testing.T) {
	base := t.TempDir()
	_, legacyPath := defaultConfigPathsIn(base)
	if err := saveConfig(legacyPath, ClientConfig{Server: "http://127.0.0.1:9371", Key: "legacy-key"}); err != nil {
		t.Fatal(err)
	}
	explicitPath := filepath.Join(t.TempDir(), "custom-client.toml")

	var out bytes.Buffer
	code := runWithConfigBaseDir([]string{"--config", explicitPath, "client", "show"}, &out, func() (string, error) {
		return base, nil
	})
	if code != exitOK {
		t.Fatalf("client show 失败：%s", out.String())
	}
	var res map[string]string
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("解析输出失败：%v", err)
	}
	if res["server"] != "" || res["key"] != "" {
		t.Fatalf("显式传入 --config 时不得迁移旧配置，实际：%v", res)
	}
}

func TestDefaultClientShowAutoMigratesLegacyConfig(t *testing.T) {
	base := t.TempDir()
	currentPath, legacyPath := defaultConfigPathsIn(base)
	if err := saveConfig(legacyPath, ClientConfig{Server: "http://127.0.0.1:9371", Key: "abcdef123456"}); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	code := runWithConfigBaseDir([]string{"client", "show"}, &out, func() (string, error) {
		return base, nil
	})
	if code != exitOK {
		t.Fatalf("默认路径 client show 失败：%s", out.String())
	}
	var res map[string]string
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("解析输出失败：%v", err)
	}
	if res["config"] != currentPath || res["server"] != "http://127.0.0.1:9371" || !strings.HasPrefix(res["key"], "abcd") {
		t.Fatalf("未自动迁移默认旧配置：%v", res)
	}
}
