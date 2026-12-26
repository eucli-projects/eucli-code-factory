package console

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConnectionFileLoadMissing(t *testing.T) {
	file := NewConnectionFile(filepath.Join(t.TempDir(), "connection.toml"))
	conn, exists, err := file.Load()
	if err != nil || exists || conn != (Connection{}) {
		t.Fatalf("文件不存在时应返回未配置且不报错：%+v，%v，%v", conn, exists, err)
	}
}

func TestConnectionFileSaveAndLoadModes(t *testing.T) {
	dir := t.TempDir()
	file := NewConnectionFile(filepath.Join(dir, "connection.toml"))

	wantExt := Connection{Mode: ModeExternal, Server: "http://127.0.0.1:47100", Key: "abcdef123456"}
	if err := file.Save(wantExt); err != nil {
		t.Fatal(err)
	}
	got, exists, err := file.Load()
	if err != nil || !exists || got != wantExt {
		t.Fatalf("外部模式读回不一致：%+v，%v，%v", got, exists, err)
	}

	wantBuiltin := Connection{Mode: ModeBuiltin, Server: "http://127.0.0.1:47100", Key: "abcdef123456"}
	if err := file.Save(wantBuiltin); err != nil {
		t.Fatal(err)
	}
	gotB, exists, err := file.Load()
	if err != nil || !exists || gotB != wantBuiltin {
		t.Fatalf("内置模式读回不一致：%+v，%v，%v", gotB, exists, err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("保存后不应残留临时文件：%s", e.Name())
		}
	}
	if len(entries) != 1 {
		t.Fatalf("目录中应只有连接配置文件：%v", entries)
	}
}

func TestConnectionFileLegacyWithoutModeLoadsAsExternal(t *testing.T) {
	file := NewConnectionFile(filepath.Join(t.TempDir(), "connection.toml"))
	if err := os.WriteFile(file.path, []byte("server = \"http://127.0.0.1:47100\"\nkey = \"secret123\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, exists, err := file.Load()
	if err != nil || !exists || got.Mode != ModeExternal || got.Server != "http://127.0.0.1:47100" || got.Key != "secret123" {
		t.Fatalf("旧版无 mode 的配置应兼容识别为 external：%+v, %v, %v", got, exists, err)
	}
}

func TestConnectionFileIncompleteAndInvalidMode(t *testing.T) {
	file := NewConnectionFile(filepath.Join(t.TempDir(), "connection.toml"))
	if err := os.WriteFile(file.path, []byte("server = \"http://127.0.0.1:47100\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := file.Load(); err == nil || !strings.Contains(err.Error(), "不完整") {
		t.Fatalf("缺少 Key 时应报错并说明不完整：%v", err)
	}

	if err := os.WriteFile(file.path, []byte("mode = \"bogus\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := file.Load(); err == nil || !strings.Contains(err.Error(), "mode") {
		t.Fatalf("非法 mode 应当报错：%v", err)
	}
}

func TestConnectionFileRejectsUnknownKey(t *testing.T) {
	file := NewConnectionFile(filepath.Join(t.TempDir(), "connection.toml"))
	if err := os.WriteFile(file.path, []byte("server = \"http://127.0.0.1:47100\"\nkey = \"k\"\nextra = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := file.Load(); err == nil {
		t.Fatal("未知键应当报错")
	}
}

func TestConnectionView(t *testing.T) {
	got := Connection{Mode: ModeExternal, Server: "http://127.0.0.1:47100", Key: "abcdef123456"}.View()
	want := ConnectionView{
		Mode:              ModeExternal,
		Configured:        true,
		Server:            "http://127.0.0.1:47100",
		KeyMasked:         "abcd********",
		ExternalServer:    "http://127.0.0.1:47100",
		ExternalKeyMasked: "abcd********",
	}
	if got != want {
		t.Fatalf("View = %+v，应为 %+v", got, want)
	}
	if unset := (Connection{}).View(); unset.Configured || unset.Server != "" || unset.KeyMasked != "" {
		t.Fatalf("未配置时不该暴露任何信息：%+v", unset)
	}
}
