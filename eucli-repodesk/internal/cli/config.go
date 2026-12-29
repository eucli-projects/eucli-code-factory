// Package cli 是 eucli-rd 客户端：解析命令，把涉及开发空间的操作交给服务器，输出机器可读的 JSON。
package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"eucli-repodesk/internal/infra/rddclient"
	"eucli-repodesk/internal/infra/tomlfile"
)

const (
	configAppDirName       = "eucli-repodesk"
	legacyConfigAppDirName = "eucli-code-factory"
	configFileName         = "client.toml"
)

// ClientConfig 是客户端配置：服务器地址与 Key。
type ClientConfig struct {
	Server string `toml:"server"`
	Key    string `toml:"key"`
}

func defaultConfigPathsIn(baseDir string) (currentPath, legacyPath string) {
	if strings.TrimSpace(baseDir) == "" {
		return "", ""
	}
	return filepath.Join(baseDir, configAppDirName, configFileName),
		filepath.Join(baseDir, legacyConfigAppDirName, configFileName)
}

// migrateLegacyConfig 在新默认配置尚未落盘时，非破坏性地迁移旧版客户端配置。
// 旧文件损坏时快速失败，不静默忽略，也不删除旧配置文件。
func migrateLegacyConfig(currentPath, legacyPath string) (bool, error) {
	if currentPath == "" || legacyPath == "" || currentPath == legacyPath {
		return false, nil
	}
	if _, err := os.Stat(currentPath); err == nil {
		return false, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("检查客户端配置 %s 失败：%w", currentPath, err)
	}
	if _, err := os.Stat(legacyPath); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, fmt.Errorf("检查旧版客户端配置 %s 失败：%w", legacyPath, err)
	}
	var legacy ClientConfig
	if err := tomlfile.Read(legacyPath, &legacy); err != nil {
		return false, fmt.Errorf("迁移旧版客户端配置 %s 失败：%w", legacyPath, err)
	}
	if err := saveConfig(currentPath, legacy); err != nil {
		return false, fmt.Errorf("写入迁移后的客户端配置 %s 失败：%w", currentPath, err)
	}
	return true, nil
}

// loadConfig 读取客户端配置；文件不存在时返回空配置。
func loadConfig(path string) (ClientConfig, error) {
	var c ClientConfig
	if path == "" {
		return c, errors.New("无法确定客户端配置文件的位置，请用 --config 指定")
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	err := tomlfile.Read(path, &c)
	return c, err
}

func saveConfig(path string, c ClientConfig) error {
	data, err := tomlfile.Encode(c)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("创建目录失败：%w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("写入 %s 失败：%w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("写入 %s 失败：%w", path, err)
	}
	return nil
}

// ready 检查连接所需的配置是否齐全。
func (c ClientConfig) ready(path string) error {
	var missing []string
	if c.Server == "" {
		missing = append(missing, "服务器地址（eucli-rd client set server <地址>）")
	}
	if c.Key == "" {
		missing = append(missing, "Key（eucli-rd client set key <Key>）")
	}
	if len(missing) > 0 {
		return fmt.Errorf("客户端配置 %s 缺少：%s", path, strings.Join(missing, "、"))
	}
	return rddclient.ValidateServer(c.Server)
}
