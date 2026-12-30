// Package console 是控制台后台：托管内置 eucli-rdd 或连接外部 eucli-rdd，
// 通过本机 websocket 接收控制台界面的请求并原样带回结果。没有业务规则，不分层。
package console

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"eucli-repodesk/internal/infra/rddclient"
	"eucli-repodesk/internal/infra/tomlfile"
)

// ConnectionMode 表示控制台连接服务器的方式。
type ConnectionMode string

const (
	// ModeBuiltin 表示自动启动并连接桌面包内置的 eucli-rdd 服务器。
	ModeBuiltin ConnectionMode = "builtin"
	// ModeExternal 表示连接用户配置的外部/独立部署 eucli-rdd 服务器。
	ModeExternal ConnectionMode = "external"
)

// Connection 是持久化在 connection.toml 中的连接配置。
// Mode 为 builtin 时，Server/Key 可选保留用户之前填过的外部服务器信息，便于随时切换。
type Connection struct {
	Mode   ConnectionMode `toml:"mode"`
	Server string         `toml:"server"`
	Key    string         `toml:"key"`
}

// ConnectionView 是给界面看的连接信息，Key 只给打码值。
type ConnectionView struct {
	Mode              ConnectionMode `json:"mode"`
	Configured        bool           `json:"configured"`
	BuiltinAvailable  bool           `json:"builtinAvailable"`
	Server            string         `json:"server"`
	KeyMasked         string         `json:"keyMasked"`
	ExternalServer    string         `json:"externalServer"`
	ExternalKeyMasked string         `json:"externalKeyMasked"`
}

// ConnectionFile 读写数据目录下的连接配置文件。
type ConnectionFile struct{ path string }

// NewConnectionFile 创建连接配置文件的读写器。
func NewConnectionFile(path string) *ConnectionFile { return &ConnectionFile{path: path} }

// Dir 返回连接配置文件所在的数据目录。
func (f *ConnectionFile) Dir() string {
	if f == nil {
		return ""
	}
	return filepath.Dir(f.path)
}

// Load 读取连接配置。文件不存在时 exists 为 false 且不报错。
// 兼容旧版未写 mode 的 connection.toml：读到旧版（仅含 server 与 key）时自动视为 external。
func (f *ConnectionFile) Load() (c Connection, exists bool, err error) {
	if _, err := os.Stat(f.path); errors.Is(err, fs.ErrNotExist) {
		return c, false, nil
	}
	if err := tomlfile.Read(f.path, &c); err != nil {
		return c, false, err
	}
	if c.Mode == "" {
		c.Mode = ModeExternal
	}
	switch c.Mode {
	case ModeBuiltin:
		return c, true, nil
	case ModeExternal:
		if c.Server == "" {
			return c, false, fmt.Errorf("连接配置 %s 不完整：%s 为空；请在控制台连接设置中重新保存", f.path, "server")
		}
		if c.Key == "" {
			return c, false, fmt.Errorf("连接配置 %s 不完整：%s 为空；请在控制台连接设置中重新保存", f.path, "key")
		}
		return c, true, nil
	default:
		return c, false, fmt.Errorf("连接配置 %s 中的 mode %q 不合法：应为 %s 或 %s", f.path, c.Mode, ModeBuiltin, ModeExternal)
	}
}

// Save 原子写入：先写同目录的临时文件，再改名覆盖。
func (f *ConnectionFile) Save(c Connection) error {
	if c.Mode == "" {
		c.Mode = ModeExternal
	}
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

// View 生成外部模式下的连接展示信息：Key 只给打码值。
func (c Connection) View() ConnectionView {
	mode := c.Mode
	if mode == "" {
		mode = ModeExternal
	}
	configured := c.Server != "" && c.Key != ""
	if mode == ModeBuiltin {
		configured = c.Server != ""
	}
	return ConnectionView{
		Mode:              mode,
		Configured:        configured,
		Server:            c.Server,
		KeyMasked:         rddclient.MaskKey(c.Key),
		ExternalServer:    c.Server,
		ExternalKeyMasked: rddclient.MaskKey(c.Key),
	}
}
