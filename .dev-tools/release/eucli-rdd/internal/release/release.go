// Package release 管理版本唯一来源 release.json：定位体系仓库根、读取与写回版本。
package release

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// FileName 是版本唯一来源，位于体系仓库根。
const FileName = "release.json"

// 三段正式版本，不允许前导零；与 fast-window 中央工具的版本规则一致。
var versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// Bump 是版本递增的级别。
type Bump string

const (
	BumpPatch Bump = "patch"
	BumpMinor Bump = "minor"
	BumpMajor Bump = "major"
)

// ParseBump 把命令行取值解析为递增级别，不认识的取值直接报错。
func ParseBump(value string) (Bump, error) {
	switch bump := Bump(value); bump {
	case BumpPatch, BumpMinor, BumpMajor:
		return bump, nil
	default:
		return "", fmt.Errorf("递增级别 %q 不合法：只能是 patch、minor 或 major", value)
	}
}

// ResolveRoot 返回体系仓库根：给定时直接校验；为空时从当前目录向上查找 release.json。
func ResolveRoot(given string) (string, error) {
	if given != "" {
		root, err := filepath.Abs(given)
		if err != nil {
			return "", fmt.Errorf("确定体系仓库根失败：%w", err)
		}
		if _, err := os.Stat(filepath.Join(root, FileName)); err != nil {
			return "", fmt.Errorf("%s 下没有 %s", root, FileName)
		}
		return root, nil
	}
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("读取当前目录失败：%w", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, FileName)); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("从当前目录向上没有找到 %s；请在体系仓库内运行，或用 -repo 指定体系仓库根", FileName)
		}
		dir = parent
	}
}

// Read 读取并校验 release.json 中的版本。
func Read(root string) (string, error) {
	path := filepath.Join(root, FileName)
	payload, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("读取 %s 失败：%w", FileName, err)
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	var file struct {
		Version string `json:"version"`
	}
	if err := decoder.Decode(&file); err != nil {
		return "", fmt.Errorf("解析 %s 失败：%w", FileName, err)
	}
	version := strings.TrimSpace(file.Version)
	if !versionPattern.MatchString(version) {
		return "", fmt.Errorf("%s 的 version %q 不合法：必须是三段正式版本（不带前导零），例如 0.1.0", FileName, file.Version)
	}
	return version, nil
}

// Next 按递增级别计算下一个版本，低位归零。
func Next(current string, bump Bump) (string, error) {
	match := versionPattern.FindStringSubmatch(current)
	if match == nil {
		return "", fmt.Errorf("当前版本 %q 不合法：必须是三段正式版本（不带前导零）", current)
	}
	parts := [3]int{}
	for i := range parts {
		value, err := strconv.Atoi(match[i+1])
		if err != nil {
			return "", fmt.Errorf("当前版本 %q 不合法：%w", current, err)
		}
		parts[i] = value
	}
	switch bump {
	case BumpMajor:
		parts = [3]int{parts[0] + 1, 0, 0}
	case BumpMinor:
		parts = [3]int{parts[0], parts[1] + 1, 0}
	case BumpPatch:
		parts[2]++
	default:
		return "", errors.New("未指定递增级别")
	}
	return fmt.Sprintf("%d.%d.%d", parts[0], parts[1], parts[2]), nil
}

// Write 把版本写回 release.json。
func Write(root, version string) error {
	if !versionPattern.MatchString(version) {
		return fmt.Errorf("版本 %q 不合法：必须是三段正式版本（不带前导零）", version)
	}
	payload, err := json.MarshalIndent(struct {
		Version string `json:"version"`
	}{version}, "", "  ")
	if err != nil {
		return fmt.Errorf("生成 %s 失败：%w", FileName, err)
	}
	if err := os.WriteFile(filepath.Join(root, FileName), append(payload, '\n'), 0o644); err != nil {
		return fmt.Errorf("写回 %s 失败：%w", FileName, err)
	}
	return nil
}
