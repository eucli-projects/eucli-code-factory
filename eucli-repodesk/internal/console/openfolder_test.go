package console

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenFolderResolvesRegisteredSpaceAndValidatesDisk(t *testing.T) {
	existingDir := t.TempDir()
	missingDir := filepath.Join(t.TempDir(), "does-not-exist")
	notADirFile := filepath.Join(existingDir, "plain.txt")
	if err := os.WriteFile(notADirFile, []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}

	spacesJSON, err := json.Marshal([]map[string]any{
		{"id": "space-ok", "root": existingDir},
		{"id": "space-missing", "root": missingDir},
		{"id": "space-file", "root": notADirFile},
	})
	if err != nil {
		t.Fatal(err)
	}

	srv := newFakeServer(t)
	srv.handle("/v1/spaces", http.StatusOK, string(spacesJSON))

	svc := newTestService(t)
	saveConn(t, svc, srv.srv.URL, "secret-key")

	var opened []string
	svc.SetFolderOpener(func(dir string) error {
		opened = append(opened, dir)
		return nil
	})

	// 1. 合法已登记目录：成功调用打开器并返回规范化路径
	raw, err := callJSON(t, svc, "spaces.openFolder", map[string]any{"space": "space-ok"})
	if err != nil {
		t.Fatalf("打开合法目录失败：%v", err)
	}
	var res OpenFolderResult
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatal(err)
	}
	wantPath := filepath.Clean(existingDir)
	if !res.OK || res.Path != wantPath {
		t.Fatalf("返回结果不符：%+v，期望 %s", res, wantPath)
	}
	if len(opened) != 1 || opened[0] != wantPath {
		t.Fatalf("打开器调用参数不符：%v", opened)
	}

	// 2. 缺参数或未知 space ID 返回 bad-params 且绝不触发打开器
	if _, err := callJSON(t, svc, "spaces.openFolder", map[string]any{}); ErrorCode(err) != "bad-params" {
		t.Fatalf("缺 space 参数应返回 bad-params，实际 %s：%v", ErrorCode(err), err)
	}
	if _, err := callJSON(t, svc, "spaces.openFolder", map[string]any{"space": "unknown"}); ErrorCode(err) != "bad-params" {
		t.Fatalf("未知 space 应返回 bad-params，实际 %s：%v", ErrorCode(err), err)
	}

	// 3. 磁盘不存在的目录或普通文件被拦截且绝不触发打开器
	if _, err := callJSON(t, svc, "spaces.openFolder", map[string]any{"space": "space-missing"}); err == nil {
		t.Fatal("不存在的本机目录应报错")
	}
	if _, err := callJSON(t, svc, "spaces.openFolder", map[string]any{"space": "space-file"}); err == nil {
		t.Fatal("普通文件路径应报错")
	}
	if len(opened) != 1 {
		t.Fatalf("失败场景不得调用系统打开器，实际调用次数 %d：%v", len(opened), opened)
	}

	// 4. 系统打开器失败时原样向上报错，不静默吞错
	svc.SetFolderOpener(func(string) error {
		return errors.New("explorer unavailable")
	})
	if _, err := callJSON(t, svc, "spaces.openFolder", map[string]any{"space": "space-ok"}); err == nil {
		t.Fatal("打开器返回错误时应向上失败")
	}
}
