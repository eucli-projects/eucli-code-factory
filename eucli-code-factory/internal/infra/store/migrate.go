package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"eucli-code-factory/internal/infra/tomlfile"
	space "eucli-code-factory/internal/space/domain"
)

// 服务器持久化数据的格式版本与迁移。
//
// 服务器数据以 server.toml 中的 format 键记录格式版本；缺少该键视为版本 1（0.3.0 之前）。
// 迁移前先对现存数据文件做只读快照备份，再按 N → N+1 逐级推进，每级写回新版本号作为提交点。
// 每一步都保持幂等：中途失败后重跑不会丢数据。

type migrationStep func(dir string, doc map[string]any) error

type migrations struct {
	subject string
	file    func(dir string) string
	steps   []migrationStep
}

func (m migrations) current() int { return len(m.steps) + 1 }

func (m migrations) run(dir string) error {
	path := m.file(dir)
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("读取 %s 失败：%w", path, err)
	}
	doc := map[string]any{}
	if err := tomlfile.DecodeLoose(data, path, &doc); err != nil {
		return err
	}
	version := 1
	if raw, ok := doc["format"]; ok {
		n, ok := raw.(int64)
		if !ok || n < 1 {
			return fmt.Errorf("%s 中的 format 应为正整数，实际为 %v", path, raw)
		}
		version = int(n)
	}
	if version > m.current() {
		return fmt.Errorf("%s 的格式版本 %d 高于本程序支持的 %d：它由更新版本的 eucli-cfd 写入，请升级 eucli-cfd",
			path, version, m.current())
	}
	if version == m.current() {
		return nil
	}
	if err := backupBeforeMigrate(dir, version, m.current()); err != nil {
		return fmt.Errorf("迁移%s前备份失败：%w", m.subject, err)
	}
	for ; version < m.current(); version++ {
		if err := m.steps[version-1](dir, doc); err != nil {
			return fmt.Errorf("迁移%s（%s）从格式 %d 到 %d 失败：%w", m.subject, dir, version, version+1, err)
		}
		doc["format"] = int64(version + 1)
		if err := writeTOML(path, doc); err != nil {
			return err
		}
	}
	return nil
}

// backupBeforeMigrate 把旧版服务器数据文件复制到 backups/v<from>-to-v<to>/，
// 目录已存在时保留初次迁移前的原始备份。
func backupBeforeMigrate(dir string, from, to int) error {
	backupDir := filepath.Join(dir, "backups", fmt.Sprintf("v%d-to-v%d", from, to))
	if _, err := os.Stat(backupDir); err == nil {
		return nil
	}
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return fmt.Errorf("创建备份目录 %s 失败：%w", backupDir, err)
	}
	for _, name := range []string{"server.toml", "spaces.json", "ports.json", "feedback.json", "jobs.json", "service-profile.json"} {
		src := filepath.Join(dir, name)
		content, err := os.ReadFile(src)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("备份 %s 失败：%w", src, err)
		}
		if err := writeFileAtomic(filepath.Join(backupDir, name), content); err != nil {
			return err
		}
	}
	return nil
}

// serverMigrations 是服务器数据的迁移步骤表：
//   - 1 → 2：去掉 max-builds、round-delay（0.3.0）
//   - 2 → 3：转型为多分支仓库登记与只读 Git 查看服务，去掉端口配置/分配表/体系反馈，
//     并清理 spaces.json 中可能残留的废弃字段，平滑保留原有已登记仓库与开发空间。
var serverMigrations = migrations{
	subject: "服务器数据",
	file:    func(dir string) string { return NewServerData(dir).configPath() },
	steps:   []migrationStep{serverV1ToV2, serverV2ToV3},
}

func serverV1ToV2(_ string, doc map[string]any) error {
	delete(doc, "max-builds")
	delete(doc, "round-delay")
	return nil
}

func serverV2ToV3(dir string, doc map[string]any) error {
	// server.toml 只保留格式版本号，彻底清除 ports 等历史配置项。
	for k := range doc {
		if k != "format" {
			delete(doc, k)
		}
	}
	if err := migrateSpacesFile(filepath.Join(dir, "spaces.json")); err != nil {
		return err
	}
	// 废弃的端口表与反馈文件已在迁移前备份，当前数据目录清理干净。
	for _, obsolete := range []string{"ports.json", "feedback.json"} {
		path := filepath.Join(dir, obsolete)
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("清理废弃文件 %s 失败：%w", path, err)
		}
	}
	return nil
}

func migrateSpacesFile(path string) error {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("读取 %s 失败：%w", path, err)
	}
	var entries []map[string]any
	if err := json.Unmarshal(raw, &entries); err != nil {
		return fmt.Errorf("解析 %s 失败：%w", path, err)
	}
	cleaned := make([]spaceJSON, 0, len(entries))
	for i, item := range entries {
		rawID, ok := item["id"].(string)
		if !ok {
			return fmt.Errorf("%s 第 %d 条记录缺少字符串类型的 id", path, i+1)
		}
		id, err := space.ParseID(rawID)
		if err != nil {
			return fmt.Errorf("%s 第 %d 条记录 id 不合法：%w", path, i+1, err)
		}
		root, ok := item["root"].(string)
		if !ok || root == "" {
			return fmt.Errorf("%s 第 %d 条记录缺少非空 root", path, i+1)
		}
		cleaned = append(cleaned, spaceJSON{ID: id.String(), Root: root})
	}
	return writeJSON(path, cleaned)
}
