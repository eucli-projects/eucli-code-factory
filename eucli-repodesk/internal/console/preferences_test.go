package console

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestPreferencesGetDefaultPartialSaveAndReset(t *testing.T) {
	s := newTestService(t)

	initialRaw, err := callJSON(t, s, "preferences.get", nil)
	if err != nil {
		t.Fatalf("首次读取默认浏览偏好失败：%v", err)
	}
	var initial BrowsePreferences
	if err := json.Unmarshal(initialRaw, &initial); err != nil {
		t.Fatal(err)
	}
	if initial.SchemaVersion != preferencesSchemaVersion || initial.DataVersion != preferencesDataVersion {
		t.Fatalf("默认浏览偏好版本不对：%+v", initial)
	}
	if len(initial.Defaults) != 0 || len(initial.Spaces) != 0 {
		t.Fatalf("未保存前 defaults 与 spaces 应为空：%+v", initial)
	}

	// 只保存全局默认设置
	defaultsRaw, err := callJSON(t, s, "preferences.save", map[string]any{
		"defaults": map[string]any{
			"includeIgnored": true,
			"browseMode":     "drilldown",
			"gitMode":        "history",
		},
	})
	if err != nil {
		t.Fatalf("保存全局默认浏览偏好失败：%v", err)
	}
	var afterDefaults BrowsePreferences
	if err := json.Unmarshal(defaultsRaw, &afterDefaults); err != nil {
		t.Fatal(err)
	}
	if afterDefaults.UpdatedAt == "" || len(afterDefaults.Defaults) == 0 {
		t.Fatalf("保存全局默认后结果不对：%+v", afterDefaults)
	}

	// 只保存单仓库记忆，不得覆盖已保存的全局默认
	spacesRaw, err := callJSON(t, s, "preferences.save", map[string]any{
		"spaces": map[string]any{
			"space-a": map[string]any{
				"includeIgnored": false,
				"browseMode":     "tree",
				"drilldownDir":   "src/pages",
			},
		},
	})
	if err != nil {
		t.Fatalf("保存单仓库记忆失败：%v", err)
	}
	var afterSpaces BrowsePreferences
	if err := json.Unmarshal(spacesRaw, &afterSpaces); err != nil {
		t.Fatal(err)
	}
	if len(afterSpaces.Defaults) == 0 || len(afterSpaces.Spaces) == 0 {
		t.Fatalf("增量保存单仓库记忆后应同时保留 defaults 与 spaces：%+v", afterSpaces)
	}

	// 核验落盘文件存在且重新读取完全一致
	diskPath := filepath.Join(s.dataDir(), preferencesFileName)
	if _, err := os.Stat(diskPath); err != nil {
		t.Fatalf("浏览偏好文件未落盘 %s：%v", diskPath, err)
	}
	reloadedRaw, err := callJSON(t, s, "preferences.get", nil)
	if err != nil {
		t.Fatal(err)
	}
	var reloaded BrowsePreferences
	if err := json.Unmarshal(reloadedRaw, &reloaded); err != nil {
		t.Fatal(err)
	}
	if string(reloaded.Defaults) != string(afterSpaces.Defaults) || string(reloaded.Spaces) != string(afterSpaces.Spaces) {
		t.Fatalf("重新读取结果不一致：%+v vs %+v", reloaded, afterSpaces)
	}

	// 清空全部单仓库记忆：传空对象 {} 应清空 spaces 同时保留 defaults
	resetRaw, err := callJSON(t, s, "preferences.save", map[string]any{
		"spaces": map[string]any{},
	})
	if err != nil {
		t.Fatalf("清空单仓库记忆失败：%v", err)
	}
	var afterReset BrowsePreferences
	if err := json.Unmarshal(resetRaw, &afterReset); err != nil {
		t.Fatal(err)
	}
	if string(afterReset.Spaces) != "{}" || len(afterReset.Defaults) == 0 {
		t.Fatalf("清空 spaces 后应为 {} 且保留 defaults：%+v", afterReset)
	}
}

func TestPreferencesRejectsInvalidParams(t *testing.T) {
	s := newTestService(t)

	badPayloads := []map[string]any{
		{"defaults": []any{"bad"}},
		{"defaults": "not-an-object"},
		{"spaces": []any{"bad"}},
		{"spaces": 42},
		{"unknownField": true},
	}
	for _, payload := range badPayloads {
		if _, err := callJSON(t, s, "preferences.save", payload); ErrorCode(err) != "bad-params" {
			t.Errorf("非法偏好参数 %+v 应返回 bad-params，实际 %s：%v", payload, ErrorCode(err), err)
		}
	}
}
