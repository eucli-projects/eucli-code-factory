package store

import (
	"path/filepath"
	"time"

	branch "eucli-code-factory/internal/branch/domain"
	space "eucli-code-factory/internal/space/domain"
)

// RegistryFile 是登记表文件名，位于 .eucli-dev-space/registry/。
const RegistryFile = "registry.json"

// SpaceFiles 读写开发空间内的配置与登记表。
type SpaceFiles struct{}

type configTOML struct {
	ID         string    `toml:"id"`
	Repo       string    `toml:"repo"`
	MainBranch string    `toml:"main-branch"`
	Ports      portsTOML `toml:"ports"`
}

type portsTOML struct {
	Base  int `toml:"base"`
	Step  int `toml:"step"`
	Slots int `toml:"slots"`
}

func configPath(root string) string {
	return filepath.Join(root, space.MarkerDir, space.ConfigFile)
}

func registryPath(root string) string {
	return filepath.Join(root, space.MarkerDir, space.RegistryDir, RegistryFile)
}

// LoadConfig 读取并校验开发空间配置。
func (SpaceFiles) LoadConfig(root string) (space.Config, error) {
	var t configTOML
	if err := readTOML(configPath(root), &t); err != nil {
		return space.Config{}, err
	}
	c := space.Config{
		ID:         space.ID(t.ID),
		Repo:       t.Repo,
		MainBranch: t.MainBranch,
		Ports:      space.PortConfig{Base: t.Ports.Base, Step: t.Ports.Step, Slots: t.Ports.Slots},
	}
	if err := c.Validate(); err != nil {
		return space.Config{}, err
	}
	return c, nil
}

// SaveConfig 写入开发空间配置。
func (SpaceFiles) SaveConfig(root string, c space.Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	return writeTOML(configPath(root), configTOML{
		ID:         c.ID.String(),
		Repo:       c.Repo,
		MainBranch: c.MainBranch,
		Ports:      portsTOML{Base: c.Ports.Base, Step: c.Ports.Step, Slots: c.Ports.Slots},
	})
}

type registryJSON struct {
	Ports    *portsTOML   `json:"ports,omitempty"`
	Branches []branchJSON `json:"branches"`
}

type branchJSON struct {
	Name         string       `json:"name"`
	Slot         int          `json:"slot"`
	Verifies     []verifyJSON `json:"verifies"`
	DebugRunning bool         `json:"debugRunning,omitempty"`
}

type verifyJSON struct {
	Commit string    `json:"commit"`
	Result string    `json:"result"`
	Reason string    `json:"reason,omitempty"`
	Time   time.Time `json:"time"`
}

// LoadRegistry 读取登记表，并校验其中的全部约束。
func (SpaceFiles) LoadRegistry(root string) (*branch.Registry, error) {
	var j registryJSON
	if err := readJSON(registryPath(root), &j); err != nil {
		return nil, err
	}
	s := branch.RegistryState{}
	if j.Ports != nil {
		s.Ports = &space.PortConfig{Base: j.Ports.Base, Step: j.Ports.Step, Slots: j.Ports.Slots}
	}
	for _, b := range j.Branches {
		bs := branch.BranchState{Name: b.Name, Slot: b.Slot, DebugRunning: b.DebugRunning}
		for _, v := range b.Verifies {
			bs.Verifies = append(bs.Verifies, branch.VerifyRecord{
				Commit: v.Commit, Result: branch.VerifyResult(v.Result), Reason: v.Reason, Time: v.Time,
			})
		}
		s.Branches = append(s.Branches, bs)
	}
	return branch.RestoreRegistry(s)
}

// SaveRegistry 写入登记表。
func (SpaceFiles) SaveRegistry(root string, r *branch.Registry) error {
	s := r.State()
	j := registryJSON{Branches: []branchJSON{}}
	if s.Ports != nil {
		j.Ports = &portsTOML{Base: s.Ports.Base, Step: s.Ports.Step, Slots: s.Ports.Slots}
	}
	for _, b := range s.Branches {
		bj := branchJSON{Name: b.Name, Slot: b.Slot, Verifies: []verifyJSON{}, DebugRunning: b.DebugRunning}
		for _, v := range b.Verifies {
			bj.Verifies = append(bj.Verifies, verifyJSON{
				Commit: v.Commit, Result: string(v.Result), Reason: v.Reason, Time: v.Time,
			})
		}
		j.Branches = append(j.Branches, bj)
	}
	return writeJSON(registryPath(root), j)
}
