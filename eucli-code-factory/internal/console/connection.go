// Package console 是控制台后台：保管服务器连接，通过本机 websocket 接收控制台界面的请求，转交 eucli-cfd 并原样带回结果。没有业务规则，不分层。
package console

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"eucli-code-factory/internal/infra/cfdclient"
	"eucli-code-factory/internal/infra/tomlfile"
)

// Connection 是服务器连接：地址与 Key。
type Connection struct {
	Server string `toml:"server"`
	Key    string `toml:"key"`
}

// ConnectionView 是给界面看的连接信息，Key 只给打码值。
type ConnectionView struct {
	Configured bool   `json:"configured"`
	Server     string `json:"server"`
	KeyMasked  string `json:"keyMasked"`
}

// ConnectionFile 读写数据目录下的连接配置文件。
type ConnectionFile struct{ path string }

// NewConnectionFile 创建连接配置文件的读写器。
func NewConnectionFile(path string) *ConnectionFile { return &ConnectionFile{path: path} }

// Load 读取连接配置。文件不存在时 configured 为 false 且不报错。
func (f *ConnectionFile) Load() (c Connection, configured bool, err error) {
	if _, err := os.Stat(f.path); errors.Is(err, fs.ErrNotExist) {
		return c, false, nil
	}
	if err := tomlfile.Read(f.path, &c); err != nil {
		return c, false, err
	}
	if c.Server == "" {
		return c, false, fmt.Errorf("连接配置 %s 不完整：%s 为空；请在控制台连接设置中重新保存", f.path, "server")
	}
	if c.Key == "" {
		return c, false, fmt.Errorf("连接配置 %s 不完整：%s 为空；请在控制台连接设置中重新保存", f.path, "key")
	}
	return c, true, nil
}

// Save 原子写入：先写同目录的临时文件，再改名覆盖。
func (f *ConnectionFile) Save(c Connection) error {
	data, err := tomlfile.Encode(c)
	if err != nil {
		return fmt.Errorf("编码连接配置失败：%w", err)
	}
	if err := os.MkdirAll(filepath.Dir(f.path), 0o755); err != nil {
		return fmt.Errorf("创建目录失败：%w", err)
	}
	tmp := f.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("写入 %s 失败：%w", tmp, err)
	}
	if err := os.Rename(tmp, f.path); err != nil {
		return fmt.Errorf("写入 %s 失败：%w", f.path, err)
	}
	return nil
}

// View 生成给界面的连接信息：Key 只给打码值。
func (c Connection) View() ConnectionView {
	return ConnectionView{Configured: c.Server != "", Server: c.Server, KeyMasked: cfdclient.MaskKey(c.Key)}
}
