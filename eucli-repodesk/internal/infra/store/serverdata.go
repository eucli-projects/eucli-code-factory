package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	space "eucli-repodesk/internal/space/domain"
)

// ServerData 读写服务器自身的数据：服务器配置与已登记的仓库/开发空间。
type ServerData struct {
	dir string
}

// NewServerData 以服务器数据目录创建 ServerData。
func NewServerData(dir string) ServerData { return ServerData{dir: dir} }

// Dir 返回服务器数据目录。
func (d ServerData) Dir() string { return d.dir }

func (d ServerData) configPath() string { return filepath.Join(d.dir, "server.toml") }
func (d ServerData) spacesPath() string { return filepath.Join(d.dir, "spaces.json") }

// ServerConfig 是服务器配置。
//
// 监听端口与访问钥匙由数据目录根下的服务画像（service-profile.json）唯一承载，
// 见 internal/infra/serviceprofile。
type ServerConfig struct{}

type serverConfigTOML struct {
	Format int `toml:"format"`
}

// ErrNoServerConfig 表示服务器尚未初始化。
var ErrNoServerConfig = errors.New("服务器尚未初始化")

// Initialized 报告服务器配置是否已落盘。
func (d ServerData) Initialized() bool {
	_, err := os.Stat(d.configPath())
	return err == nil
}

// Migrate 把服务器数据迁移到当前格式；尚未初始化时不做任何事。
func (d ServerData) Migrate() error {
	if !d.Initialized() {
		return nil
	}
	return serverMigrations.run(d.dir)
}

// LoadServerConfig 读取并校验服务器配置。配置必须已是当前格式，见 Migrate。
func (d ServerData) LoadServerConfig() (ServerConfig, error) {
	if _, err := os.Stat(d.configPath()); errors.Is(err, fs.ErrNotExist) {
		return ServerConfig{}, fmt.Errorf("%s 不存在：%w", d.configPath(), ErrNoServerConfig)
	}
	var t serverConfigTOML
	if err := readTOML(d.configPath(), &t); err != nil {
		return ServerConfig{}, err
	}
	if t.Format != serverMigrations.current() {
		return ServerConfig{}, fmt.Errorf("%s 的格式版本为 %d，应为 %d", d.configPath(), t.Format, serverMigrations.current())
	}
	return ServerConfig{}, nil
}

// SaveServerConfig 写入服务器配置，带当前格式版本。
func (d ServerData) SaveServerConfig(ServerConfig) error {
	t := serverConfigTOML{Format: serverMigrations.current()}
	return writeTOML(d.configPath(), t)
}

type spaceJSON struct {
	ID      string `json:"id"`
	Root    string `json:"root"`
	IconSVG string `json:"iconSvg,omitempty"`
}

// LoadSpaces 读取已登记的开发空间与 Git 仓库；尚无登记时返回空列表。
func (d ServerData) LoadSpaces() ([]space.Registration, error) {
	var list []spaceJSON
	if _, err := os.Stat(d.spacesPath()); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err := readJSON(d.spacesPath(), &list); err != nil {
		return nil, err
	}
	out := make([]space.Registration, 0, len(list))
	for _, s := range list {
		id, err := space.ParseID(s.ID)
		if err != nil {
			return nil, fmt.Errorf("%s 损坏：%w", d.spacesPath(), err)
		}
		if s.Root == "" {
			return nil, fmt.Errorf("%s 损坏：条目 %s 缺少 root", d.spacesPath(), id)
		}
		out = append(out, space.Registration{ID: id, Root: s.Root, IconSVG: s.IconSVG})
	}
	return out, nil
}

// SaveSpaces 写入已登记的开发空间与 Git 仓库。
func (d ServerData) SaveSpaces(list []space.Registration) error {
	out := make([]spaceJSON, 0, len(list))
	for _, s := range list {
		out = append(out, spaceJSON{ID: s.ID.String(), Root: s.Root, IconSVG: s.IconSVG})
	}
	return writeJSON(d.spacesPath(), out)
}
