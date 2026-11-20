// Package store 读写持久化数据：开发空间配置、登记表、合并队列状态、种子、服务器自身数据，以及运行区目录。
package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"eucli-code-factory/internal/infra/tomlfile"
)

// writeFileAtomic 先写临时文件再改名，避免写到一半留下损坏的文件。
func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建目录 %s 失败：%w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("创建临时文件失败：%w", err)
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("写入 %s 失败：%w", path, err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("写入 %s 失败：%w", path, err)
	}
	return nil
}

func readTOML(path string, v any) error { return tomlfile.Read(path, v) }

func writeTOML(path string, v any) error {
	data, err := tomlfile.Encode(v)
	if err != nil {
		return fmt.Errorf("编码 %s 失败：%w", path, err)
	}
	return writeFileAtomic(path, data)
}

// readJSON 严格解析 JSON：出现无法识别的字段时报错。
func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("读取 %s 失败：%w", path, err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("解析 %s 失败：%w", path, err)
	}
	return nil
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("编码 %s 失败：%w", path, err)
	}
	return writeFileAtomic(path, append(data, '\n'))
}
