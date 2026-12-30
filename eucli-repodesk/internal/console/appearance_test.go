package console

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestAppearanceGetDefaultAndPartialSave(t *testing.T) {
	s := newTestService(t)

	initialRaw, err := callJSON(t, s, "appearance.get", nil)
	if err != nil {
		t.Fatalf("首次读取默认外观配置失败：%v", err)
	}
	var initial AppearanceSettings
	if err := json.Unmarshal(initialRaw, &initial); err != nil {
		t.Fatal(err)
	}
	if initial.SchemaVersion != appearanceSchemaVersion || initial.DataVersion != appearanceDataVersion {
		t.Fatalf("默认外观版本不对：%+v", initial)
	}
	if len(initial.Theme) != 0 || len(initial.Wallpaper) != 0 {
		t.Fatalf("未保存前 theme 与 wallpaper 应为空：%+v", initial)
	}

	// 只保存 theme
	themeRaw, err := callJSON(t, s, "appearance.save", map[string]any{
		"theme": map[string]any{"activePresetId": "catppuccin-mocha", "customPresets": []any{}},
	})
	if err != nil {
		t.Fatalf("保存主题失败：%v", err)
	}
	var afterTheme AppearanceSettings
	if err := json.Unmarshal(themeRaw, &afterTheme); err != nil {
		t.Fatal(err)
	}
	if afterTheme.UpdatedAt == "" || string(afterTheme.Theme) == "" {
		t.Fatalf("保存主题后结果不对：%+v", afterTheme)
	}

	// 只保存 wallpaper，不能覆盖已保存的 theme
	wpRaw, err := callJSON(t, s, "appearance.save", map[string]any{
		"wallpaper": map[string]any{"enabled": true, "activeId": "builtin-misty-peaks"},
	})
	if err != nil {
		t.Fatalf("保存壁纸设置失败：%v", err)
	}
	var afterWP AppearanceSettings
	if err := json.Unmarshal(wpRaw, &afterWP); err != nil {
		t.Fatal(err)
	}
	if string(afterWP.Theme) == "" || string(afterWP.Wallpaper) == "" {
		t.Fatalf("增量保存壁纸后应同时保留 theme 与 wallpaper：%+v", afterWP)
	}

	// 再次读取验证落盘持久化
	reloadedRaw, err := callJSON(t, s, "appearance.get", nil)
	if err != nil {
		t.Fatal(err)
	}
	var reloaded AppearanceSettings
	if err := json.Unmarshal(reloadedRaw, &reloaded); err != nil {
		t.Fatal(err)
	}
	if string(reloaded.Theme) != string(afterWP.Theme) || string(reloaded.Wallpaper) != string(afterWP.Wallpaper) {
		t.Fatalf("重新读取结果不一致：%+v vs %+v", reloaded, afterWP)
	}
}

func TestWallpaperRoundtripAndSecurityValidation(t *testing.T) {
	s := newTestService(t)
	payload := base64.StdEncoding.EncodeToString([]byte("fake-webp-bytes"))
	dataURL := "data:image/webp;base64," + payload
	relPath := "wallpapers/wp-test_1.webp"

	// 拒绝非法路径与格式
	badCases := []wallpaperWriteParams{
		{RelPath: "../escape.webp", DataURL: dataURL},
		{RelPath: "wallpapers/bad id.webp", DataURL: dataURL},
		{RelPath: "wallpapers/evil.svg", DataURL: "data:image/svg+xml;base64," + payload},
		{RelPath: "other/a.webp", DataURL: dataURL},
		{RelPath: relPath, DataURL: "data:image/png;base64," + payload}, // MIME 不匹配
		{RelPath: relPath, DataURL: "not-a-data-url"},
	}
	for _, tc := range badCases {
		if _, err := callJSON(t, s, "wallpaper.write", tc); ErrorCode(err) != "bad-params" {
			t.Errorf("非法壁纸写入 %+v 应返回 bad-params，实际 %s：%v", tc, ErrorCode(err), err)
		}
	}

	// 合法写入 -> 磁盘存在 -> 读取一致 -> 删除清理 -> 幂等删除
	if _, err := callJSON(t, s, "wallpaper.write", wallpaperWriteParams{RelPath: relPath, DataURL: dataURL}); err != nil {
		t.Fatalf("写入壁纸失败：%v", err)
	}
	diskPath := filepath.Join(s.dataDir(), "wallpapers", "wp-test_1.webp")
	if _, err := os.Stat(diskPath); err != nil {
		t.Fatalf("壁纸文件未写入数据目录 %s：%v", diskPath, err)
	}

	readRaw, err := callJSON(t, s, "wallpaper.read", wallpaperPathParams{RelPath: relPath})
	if err != nil {
		t.Fatalf("读取壁纸失败：%v", err)
	}
	var readResp struct {
		RelPath string `json:"relPath"`
		DataURL string `json:"dataUrl"`
	}
	if err := json.Unmarshal(readRaw, &readResp); err != nil {
		t.Fatal(err)
	}
	if readResp.RelPath != relPath || readResp.DataURL != dataURL {
		t.Fatalf("读取结果不匹配：%+v", readResp)
	}

	if _, err := callJSON(t, s, "wallpaper.delete", wallpaperPathParams{RelPath: relPath}); err != nil {
		t.Fatalf("删除壁纸失败：%v", err)
	}
	if _, err := os.Stat(diskPath); !os.IsNotExist(err) {
		t.Fatalf("删除后文件仍存在：%v", err)
	}
	// 二次删除幂等
	if _, err := callJSON(t, s, "wallpaper.delete", wallpaperPathParams{RelPath: relPath}); err != nil {
		t.Fatalf("重复删除应幂等成功：%v", err)
	}
	// 已删除的文件读取应报错
	if _, err := callJSON(t, s, "wallpaper.read", wallpaperPathParams{RelPath: relPath}); err == nil {
		t.Fatal("读取不存在的壁纸应报错")
	}
}
