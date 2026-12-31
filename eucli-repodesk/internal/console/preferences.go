package console

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	preferencesSchemaVersion = 1
	preferencesDataVersion   = 1
	preferencesFileName      = "preferences.json"
)

// BrowsePreferences 持久化桌面端的全局默认浏览偏好与单仓库级别独立记忆（落在 <dataDir>/preferences.json）。
type BrowsePreferences struct {
	SchemaVersion int             `json:"schemaVersion"`
	DataVersion   int             `json:"dataVersion"`
	Defaults      json.RawMessage `json:"defaults,omitempty"`
	Spaces        json.RawMessage `json:"spaces,omitempty"`
	UpdatedAt     string          `json:"updatedAt,omitempty"`
}

type preferencesPatch struct {
	Defaults json.RawMessage `json:"defaults"`
	Spaces   json.RawMessage `json:"spaces"`
}

// preferencesMethods 是桌面端全局默认浏览偏好与单仓库记忆读写的方法组。
var preferencesMethods = map[string]handler{
	"preferences.get": func(_ context.Context, s *Service, _ json.RawMessage) (any, error) {
		return s.getPreferences()
	},
	"preferences.save": func(_ context.Context, s *Service, raw json.RawMessage) (any, error) {
		patch, err := decode[preferencesPatch](raw)
		if err != nil {
			return nil, err
		}
		if err := validatePreferencesPatch(patch); err != nil {
			return nil, err
		}
		return s.savePreferences(patch)
	},
}

func defaultPreferences() BrowsePreferences {
	return BrowsePreferences{
		SchemaVersion: preferencesSchemaVersion,
		DataVersion:   preferencesDataVersion,
	}
}

func validatePreferencesPatch(patch preferencesPatch) error {
	if hasJSONPatch(patch.Defaults) && !isJSONObject(patch.Defaults) {
		return &paramsError{msg: "参数 defaults 必须是 JSON 对象"}
	}
	if hasJSONPatch(patch.Spaces) && !isJSONObject(patch.Spaces) {
		return &paramsError{msg: "参数 spaces 必须是 JSON 对象"}
	}
	return nil
}

func isJSONObject(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) >= 2 && trimmed[0] == '{' && trimmed[len(trimmed)-1] == '}'
}

func (s *Service) preferencesPath() string {
	return filepath.Join(s.dataDir(), preferencesFileName)
}

func (s *Service) getPreferences() (BrowsePreferences, error) {
	s.prefsMu.Lock()
	defer s.prefsMu.Unlock()
	return readPreferencesFile(s.preferencesPath())
}

func (s *Service) savePreferences(patch preferencesPatch) (BrowsePreferences, error) {
	s.prefsMu.Lock()
	defer s.prefsMu.Unlock()

	path := s.preferencesPath()
	current, err := readPreferencesFile(path)
	if err != nil {
		return BrowsePreferences{}, err
	}
	current.SchemaVersion = preferencesSchemaVersion
	current.DataVersion = preferencesDataVersion
	if hasJSONPatch(patch.Defaults) {
		current.Defaults = patch.Defaults
	}
	if hasJSONPatch(patch.Spaces) {
		current.Spaces = patch.Spaces
	}
	current.UpdatedAt = time.Now().UTC().Format(time.RFC3339)

	if err := writePreferencesFile(path, current); err != nil {
		return BrowsePreferences{}, err
	}
	return current, nil
}

func readPreferencesFile(path string) (BrowsePreferences, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return defaultPreferences(), nil
		}
		return BrowsePreferences{}, fmt.Errorf("读取浏览偏好配置失败：%w", err)
	}
	var doc BrowsePreferences
	if err := json.Unmarshal(raw, &doc); err != nil {
		return BrowsePreferences{}, fmt.Errorf("解析浏览偏好配置失败：%w", err)
	}
	if doc.SchemaVersion == 0 {
		doc.SchemaVersion = preferencesSchemaVersion
	}
	if doc.DataVersion == 0 {
		doc.DataVersion = preferencesDataVersion
	}
	return doc, nil
}

func writePreferencesFile(path string, doc BrowsePreferences) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("创建浏览偏好配置目录失败：%w", err)
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("编码浏览偏好配置失败：%w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("写入浏览偏好临时文件失败：%w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("替换浏览偏好配置文件失败：%w", err)
	}
	return nil
}
