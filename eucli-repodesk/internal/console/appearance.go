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
	appearanceSchemaVersion = 1
	appearanceDataVersion   = 1
	appearanceFileName      = "appearance.json"
)

// AppearanceSettings 持久化桌面端的颜色主题与壁纸设置（落在 <dataDir>/appearance.json）。
type AppearanceSettings struct {
	SchemaVersion int             `json:"schemaVersion"`
	DataVersion   int             `json:"dataVersion"`
	Theme         json.RawMessage `json:"theme,omitempty"`
	Wallpaper     json.RawMessage `json:"wallpaper,omitempty"`
	UpdatedAt     string          `json:"updatedAt,omitempty"`
}

type appearancePatch struct {
	Theme     json.RawMessage `json:"theme"`
	Wallpaper json.RawMessage `json:"wallpaper"`
}

type wallpaperWriteParams struct {
	RelPath string `json:"relPath"`
	DataURL string `json:"dataUrl"`
}

type wallpaperPathParams struct {
	RelPath string `json:"relPath"`
}

// appearanceMethods 是颜色主题设置与壁纸素材读写的方法组。
var appearanceMethods = map[string]handler{
	"appearance.get": func(_ context.Context, s *Service, _ json.RawMessage) (any, error) {
		return s.getAppearance()
	},
	"appearance.save": func(_ context.Context, s *Service, raw json.RawMessage) (any, error) {
		patch, err := decode[appearancePatch](raw)
		if err != nil {
			return nil, err
		}
		return s.saveAppearance(patch)
	},
	"wallpaper.write": func(_ context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[wallpaperWriteParams](raw)
		if err != nil {
			return nil, err
		}
		if err := writeWallpaperFile(s.dataDir(), p.RelPath, p.DataURL); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "relPath": p.RelPath}, nil
	},
	"wallpaper.read": func(_ context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[wallpaperPathParams](raw)
		if err != nil {
			return nil, err
		}
		dataURL, err := readWallpaperFile(s.dataDir(), p.RelPath)
		if err != nil {
			return nil, err
		}
		return map[string]any{"relPath": p.RelPath, "dataUrl": dataURL}, nil
	},
	"wallpaper.delete": func(_ context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[wallpaperPathParams](raw)
		if err != nil {
			return nil, err
		}
		if err := removeWallpaperFile(s.dataDir(), p.RelPath); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "relPath": p.RelPath}, nil
	},
}

func defaultAppearance() AppearanceSettings {
	return AppearanceSettings{
		SchemaVersion: appearanceSchemaVersion,
		DataVersion:   appearanceDataVersion,
	}
}

func (s *Service) appearancePath() string {
	return filepath.Join(s.dataDir(), appearanceFileName)
}

func (s *Service) getAppearance() (AppearanceSettings, error) {
	s.appearanceMu.Lock()
	defer s.appearanceMu.Unlock()
	return readAppearanceFile(s.appearancePath())
}

func (s *Service) saveAppearance(patch appearancePatch) (AppearanceSettings, error) {
	s.appearanceMu.Lock()
	defer s.appearanceMu.Unlock()

	path := s.appearancePath()
	current, err := readAppearanceFile(path)
	if err != nil {
		return AppearanceSettings{}, err
	}
	current.SchemaVersion = appearanceSchemaVersion
	current.DataVersion = appearanceDataVersion
	if hasJSONPatch(patch.Theme) {
		current.Theme = patch.Theme
	}
	if hasJSONPatch(patch.Wallpaper) {
		current.Wallpaper = patch.Wallpaper
	}
	current.UpdatedAt = time.Now().UTC().Format(time.RFC3339)

	if err := writeAppearanceFile(path, current); err != nil {
		return AppearanceSettings{}, err
	}
	return current, nil
}

func hasJSONPatch(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null"))
}

func readAppearanceFile(path string) (AppearanceSettings, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return defaultAppearance(), nil
		}
		return AppearanceSettings{}, fmt.Errorf("读取外观配置失败：%w", err)
	}
	var doc AppearanceSettings
	if err := json.Unmarshal(raw, &doc); err != nil {
		return AppearanceSettings{}, fmt.Errorf("解析外观配置失败：%w", err)
	}
	if doc.SchemaVersion == 0 {
		doc.SchemaVersion = appearanceSchemaVersion
	}
	if doc.DataVersion == 0 {
		doc.DataVersion = appearanceDataVersion
	}
	return doc, nil
}

func writeAppearanceFile(path string, doc AppearanceSettings) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("创建外观配置目录失败：%w", err)
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("编码外观配置失败：%w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("写入外观配置临时文件失败：%w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("替换外观配置文件失败：%w", err)
	}
	return nil
}
