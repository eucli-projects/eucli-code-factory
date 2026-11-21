package serviceprofile

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeProfile(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(Path(dir), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSaveThenLoad(t *testing.T) {
	dir := t.TempDir()
	key, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	if err := Save(dir, Profile{Port: 47100, Key: key}); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.Port != 47100 || got.Key != key {
		t.Fatalf("读回画像不一致：%+v", got)
	}
	if info, err := os.Stat(Path(dir)); err != nil || info.Size() == 0 {
		t.Fatalf("画像应落盘且非空：%v", err)
	}
	if filepath.Base(Path(dir)) != FileName {
		t.Fatalf("画像文件名应为 %s，实际 %s", FileName, filepath.Base(Path(dir)))
	}
}

func TestSaveRejectsInvalidProfile(t *testing.T) {
	dir := t.TempDir()
	for name, profile := range map[string]Profile{
		"端口过小": {Port: 0, Key: "k"},
		"端口过大": {Port: 70000, Key: "k"},
		"钥匙为空": {Port: 47100, Key: "   "},
	} {
		if err := Save(dir, profile); err == nil {
			t.Fatalf("%s 应被拒绝：%+v", name, profile)
		}
	}
	if _, err := os.Stat(Path(dir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("被拒绝的画像不应落盘")
	}
}

func TestLoadMissingProfileKeepsNotExist(t *testing.T) {
	_, err := Load(t.TempDir())
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("缺失画像应保留 os.ErrNotExist，实际：%v", err)
	}
}

func TestLoadRejectsInvalidContent(t *testing.T) {
	cases := map[string]string{
		"缺端口":     `{ "key": "k" }`,
		"缺钥匙":     `{ "port": 47100 }`,
		"端口越界":    `{ "port": 0, "key": "k" }`,
		"钥匙不是字符串": `{ "port": 47100, "key": 1 }`,
		"钥匙为空":    `{ "port": 47100, "key": "  " }`,
		"不是 JSON": `port = 47100`,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeProfile(t, dir, content)
			if _, err := Load(dir); err == nil {
				t.Fatalf("内容 %s 应被拒绝", content)
			}
		})
	}
}

func TestParseToleratesUnknownFields(t *testing.T) {
	dir := t.TempDir()
	writeProfile(t, dir, `{ "port": 47100, "key": " k ", "note": "平台写入的其他字段" }`)
	got, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.Key != "k" {
		t.Fatalf("钥匙应去空白后为 k，实际 %q", got.Key)
	}
}

func TestGenerateProducesLongRandomKey(t *testing.T) {
	first, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	second, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != randomBytes*2 || first == second {
		t.Fatalf("随机钥匙不符合预期：%q / %q", first, second)
	}
	if strings.TrimSpace(first) != first {
		t.Fatalf("随机钥匙不应含空白：%q", first)
	}
}
