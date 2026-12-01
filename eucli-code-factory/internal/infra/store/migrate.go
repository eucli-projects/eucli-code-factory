package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"eucli-code-factory/internal/infra/tomlfile"
	port "eucli-code-factory/internal/port/domain"
)

// 持久化数据的格式版本与迁移。
//
// 每组数据（开发空间、服务器数据）以一个 TOML 文件中的 format 键记录格式版本；缺少该键视为版本 1
// （0.3.0 之前）。迁移按版本逐级执行：第 i 步把数据从版本 i+1 迁到 i+2，完成后立即写回新的版本号，
// 版本号是每一步的提交点。每一步都必须幂等：中途失败后重跑同一步，结果不变。
// 以后再改格式，只需在对应的步骤表末尾追加一步。

// migrationStep 迁移一级：doc 是记录版本号的那个 TOML 文件的内容，步骤可直接修改它（由调用方写回）；
// 其他文件由步骤自行读写。
type migrationStep func(dir string, doc map[string]any) error

type migrations struct {
	subject string
	file    func(dir string) string // 记录版本号的 TOML 文件
	steps   []migrationStep
}

// current 返回当前格式版本。
func (m migrations) current() int { return len(m.steps) + 1 }

// run 把 dir 中的数据迁移到当前格式；已是当前格式时不做任何事。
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

// spaceMigrations 是开发空间数据的迁移，版本号记在 eucli-dev-space.toml。
var spaceMigrations = migrations{
	subject: "开发空间",
	file:    configPath,
	steps:   []migrationStep{spaceV1ToV2},
}

// spaceV1ToV2：0.3.0 取消槽位端口段、自测与调试实例。配置去掉 [ports]；登记表的分支只保留名称。
func spaceV1ToV2(root string, doc map[string]any) error {
	delete(doc, "ports")
	path := registryPath(root)
	var reg map[string]any
	if err := readJSONLoose(path, &reg); err != nil {
		return err
	}
	raw, _ := reg["branches"].([]any)
	branches := make([]map[string]any, 0, len(raw))
	for _, b := range raw {
		entry, ok := b.(map[string]any)
		if !ok {
			return fmt.Errorf("%s 中的分支记录不是对象：%v", path, b)
		}
		name, ok := entry["name"].(string)
		if !ok {
			return fmt.Errorf("%s 中有分支记录缺少 name", path)
		}
		branches = append(branches, map[string]any{"name": name})
	}
	return writeJSON(path, map[string]any{"branches": branches})
}

// serverMigrations 是服务器数据的迁移，版本号记在 server.toml。
var serverMigrations = migrations{
	subject: "服务器数据",
	file:    func(dir string) string { return NewServerData(dir).configPath() },
	steps:   []migrationStep{serverV1ToV2},
}

// serverV1ToV2：0.3.0 取消作业机制与同时构建上限，改为全局端口分配。去掉 max-builds、round-delay，
// 补上缺省端口范围。
func serverV1ToV2(_ string, doc map[string]any) error {
	delete(doc, "max-builds")
	delete(doc, "round-delay")
	if _, ok := doc["ports"]; !ok {
		r := port.DefaultRange()
		doc["ports"] = map[string]any{"from": int64(r.From), "to": int64(r.To)}
	}
	return nil
}

// readJSONLoose 宽松解析 JSON，只用于迁移旧格式数据。
func readJSONLoose(path string, v any) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s 不存在", path)
	}
	if err != nil {
		return fmt.Errorf("读取 %s 失败：%w", path, err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("解析 %s 失败：%w", path, err)
	}
	return nil
}
