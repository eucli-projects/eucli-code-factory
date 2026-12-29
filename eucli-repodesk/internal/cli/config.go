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

// ClientConfig 是客户端配置：服务器地址与 Key。
type ClientConfig struct {
	Server string `toml:"server"`
	Key    string `toml:"key"`
}

func defaultConfigPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "eucli-repodesk", "client.toml")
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
