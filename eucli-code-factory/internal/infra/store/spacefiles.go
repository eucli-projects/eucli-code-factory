package store

import (
	"fmt"
	"path/filepath"

	branch "eucli-code-factory/internal/branch/domain"
	space "eucli-code-factory/internal/space/domain"
)

// RegistryFile 是登记表文件名，位于 .eucli-dev-space/registry/。
const RegistryFile = "registry.json"

// SpaceFiles 读写开发空间内的配置、登记表与 PR 账本。
type SpaceFiles struct{}

type configTOML struct {
	Format     int    `toml:"format"`
	ID         string `toml:"id"`
	Repo       string `toml:"repo"`
	MainBranch string `toml:"main-branch"`
}

func configPath(root string) string {
	return filepath.Join(root, space.MarkerDir, space.ConfigFile)
}

func registryPath(root string) string {
	return filepath.Join(root, space.MarkerDir, space.RegistryDir, RegistryFile)
}

// Migrate 把开发空间内的持久化数据迁移到当前格式。
func (SpaceFiles) Migrate(root string) error {
	return spaceMigrations.run(root)
}

// LoadConfig 读取并校验开发空间配置。配置必须已是当前格式，见 Migrate。
func (SpaceFiles) LoadConfig(root string) (space.Config, error) {
	var t configTOML
	if err := readTOML(configPath(root), &t); err != nil {
		return space.Config{}, err
	}
	if t.Format != spaceMigrations.current() {
		return space.Config{}, fmt.Errorf("%s 的格式版本为 %d，应为 %d", configPath(root), t.Format, spaceMigrations.current())
	}
	c := space.Config{ID: space.ID(t.ID), Repo: t.Repo, MainBranch: t.MainBranch}
	if err := c.Validate(); err != nil {
		return space.Config{}, err
	}
	return c, nil
}

// SaveConfig 写入开发空间配置，带当前格式版本。
func (SpaceFiles) SaveConfig(root string, c space.Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	return writeTOML(configPath(root), configTOML{
		Format:     spaceMigrations.current(),
		ID:         c.ID.String(),
		Repo:       c.Repo,
		MainBranch: c.MainBranch,
	})
}

type registryJSON struct {
	Branches []branchJSON `json:"branches"`
}

type branchJSON struct {
	Name string `json:"name"`
}

// LoadRegistry 读取登记表，并校验其中的全部约束。
func (SpaceFiles) LoadRegistry(root string) (*branch.Registry, error) {
	var j registryJSON
	if err := readJSON(registryPath(root), &j); err != nil {
		return nil, err
	}
	s := branch.RegistryState{}
	for _, b := range j.Branches {
		s.Branches = append(s.Branches, b.Name)
	}
	return branch.RestoreRegistry(s)
}

// SaveRegistry 写入登记表。
func (SpaceFiles) SaveRegistry(root string, r *branch.Registry) error {
	j := registryJSON{Branches: []branchJSON{}}
	for _, name := range r.State().Branches {
		j.Branches = append(j.Branches, branchJSON{Name: name})
	}
	return writeJSON(registryPath(root), j)
}
