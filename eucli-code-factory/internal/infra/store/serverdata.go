package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	port "eucli-code-factory/internal/port/domain"
	space "eucli-code-factory/internal/space/domain"
)

// ServerData 读写服务器自身的数据：服务器配置、已登记的开发空间、全局端口分配表。
type ServerData struct {
	dir string
}

// NewServerData 以服务器数据目录创建 ServerData。
func NewServerData(dir string) ServerData { return ServerData{dir: dir} }

// Dir 返回服务器数据目录。
func (d ServerData) Dir() string { return d.dir }

func (d ServerData) configPath() string { return filepath.Join(d.dir, "server.toml") }
func (d ServerData) spacesPath() string { return filepath.Join(d.dir, "spaces.json") }
func (d ServerData) portsPath() string  { return filepath.Join(d.dir, "ports.json") }

// ServerConfig 是服务器配置。
//
// 监听端口与访问钥匙不在其中：它们由数据目录根下的服务画像（service-profile.json）唯一承载，
// 见 internal/infra/serviceprofile。同一件事只存一处，平台改画像、服务器读画像，不会分家。
type ServerConfig struct {
	Ports port.Range // 开分支时分配端口的范围
}

type serverConfigTOML struct {
	Format int `toml:"format"`
	Ports  struct {
		From int `toml:"from"`
		To   int `toml:"to"`
	} `toml:"ports"`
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
	c := ServerConfig{Ports: port.Range{From: t.Ports.From, To: t.Ports.To}}
	if err := c.Ports.Validate(); err != nil {
		return ServerConfig{}, fmt.Errorf("%s：%w", d.configPath(), err)
	}
	return c, nil
}

// SaveServerConfig 写入服务器配置，带当前格式版本。
func (d ServerData) SaveServerConfig(c ServerConfig) error {
	if err := c.Ports.Validate(); err != nil {
		return err
	}
	t := serverConfigTOML{Format: serverMigrations.current()}
	t.Ports.From, t.Ports.To = c.Ports.From, c.Ports.To
	return writeTOML(d.configPath(), t)
}

type spaceJSON struct {
	ID   string `json:"id"`
	Root string `json:"root"`
}

// LoadSpaces 读取已登记的开发空间；尚无登记时返回空列表。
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
		out = append(out, space.Registration{ID: id, Root: s.Root})
	}
	return out, nil
}

// SaveSpaces 写入已登记的开发空间。
func (d ServerData) SaveSpaces(list []space.Registration) error {
	out := make([]spaceJSON, 0, len(list))
	for _, s := range list {
		out = append(out, spaceJSON{ID: s.ID.String(), Root: s.Root})
	}
	return writeJSON(d.spacesPath(), out)
}

type portJSON struct {
	Port   int    `json:"port"`
	Space  string `json:"space"`
	Branch string `json:"branch"`
	Name   string `json:"name"`
}

// LoadPorts 读取全局端口分配表；尚无记录时返回空表。
func (d ServerData) LoadPorts() (*port.Table, error) {
	var list []portJSON
	if _, err := os.Stat(d.portsPath()); errors.Is(err, fs.ErrNotExist) {
		return port.NewTable(), nil
	}
	if err := readJSON(d.portsPath(), &list); err != nil {
		return nil, err
	}
	items := make([]port.Allocation, 0, len(list))
	for _, p := range list {
		items = append(items, port.Allocation{Owner: port.Owner{Space: p.Space, Branch: p.Branch}, Name: p.Name, Port: p.Port})
	}
	t, err := port.RestoreTable(items)
	if err != nil {
		return nil, fmt.Errorf("%s：%w", d.portsPath(), err)
	}
	return t, nil
}

// SavePorts 写入全局端口分配表。
func (d ServerData) SavePorts(t *port.Table) error {
	items := t.State()
	out := make([]portJSON, 0, len(items))
	for _, a := range items {
		out = append(out, portJSON{Port: a.Port, Space: a.Owner.Space, Branch: a.Owner.Branch, Name: a.Name})
	}
	return writeJSON(d.portsPath(), out)
}
