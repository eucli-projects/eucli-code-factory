package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	job "eucli-code-factory/internal/job/domain"
	space "eucli-code-factory/internal/space/domain"
)

// ServerData 读写服务器自身的数据：服务器配置、已登记的开发空间、作业记录。
type ServerData struct {
	dir string
}

// NewServerData 以服务器数据目录创建 ServerData。
func NewServerData(dir string) ServerData { return ServerData{dir: dir} }

// Dir 返回服务器数据目录。
func (d ServerData) Dir() string { return d.dir }

func (d ServerData) configPath() string { return filepath.Join(d.dir, "server.toml") }
func (d ServerData) spacesPath() string { return filepath.Join(d.dir, "spaces.json") }
func (d ServerData) jobsPath() string   { return filepath.Join(d.dir, "jobs.json") }

// ServerConfig 是服务器配置。
//
// 监听端口与访问钥匙不在其中：它们由数据目录根下的服务画像（service-profile.json）唯一承载，
// 见 internal/infra/serviceprofile。同一件事只存一处，平台改画像、服务器读画像，不会分家。
type ServerConfig struct {
	MaxBuilds int `toml:"max-builds"`
	// RoundDelay 是已废弃字段，仅用于宽容读取旧版 server.toml 的 round-delay 而不报错；
	// 写入时不再输出该键，值也不会被使用。
	RoundDelay int `toml:"round-delay,omitempty"`
}

// ErrNoServerConfig 表示服务器尚未初始化。
var ErrNoServerConfig = errors.New("服务器尚未初始化")

// Initialized 报告服务器配置是否已落盘。
func (d ServerData) Initialized() bool {
	_, err := os.Stat(d.configPath())
	return err == nil
}

// LoadServerConfig 读取服务器配置。
func (d ServerData) LoadServerConfig() (ServerConfig, error) {
	var c ServerConfig
	if _, err := os.Stat(d.configPath()); errors.Is(err, fs.ErrNotExist) {
		return c, fmt.Errorf("%s 不存在：%w", d.configPath(), ErrNoServerConfig)
	}
	err := readTOML(d.configPath(), &c)
	return c, err
}

// SaveServerConfig 写入服务器配置；已废弃的 RoundDelay 一律清零，不写入该键。
func (d ServerData) SaveServerConfig(c ServerConfig) error {
	c.RoundDelay = 0
	return writeTOML(d.configPath(), c)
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

type jobJSON struct {
	ID       string          `json:"id"`
	Kind     string          `json:"kind"`
	Space    string          `json:"space,omitempty"`
	Target   string          `json:"target,omitempty"`
	State    string          `json:"state"`
	Reason   string          `json:"reason,omitempty"`
	Result   json.RawMessage `json:"result,omitempty"`
	Created  time.Time       `json:"created"`
	Started  time.Time       `json:"started"`
	Finished time.Time       `json:"finished"`
}

// LoadJobs 读取作业记录；尚无记录时返回空列表。
func (d ServerData) LoadJobs() ([]job.Job, error) {
	var list []jobJSON
	if _, err := os.Stat(d.jobsPath()); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err := readJSON(d.jobsPath(), &list); err != nil {
		return nil, err
	}
	out := make([]job.Job, 0, len(list))
	for _, j := range list {
		out = append(out, job.Job{
			ID: job.ID(j.ID), Kind: job.Kind(j.Kind), Space: j.Space, Target: j.Target,
			State: job.State(j.State), Reason: j.Reason, Result: j.Result,
			Created: j.Created, Started: j.Started, Finished: j.Finished,
		})
	}
	return out, nil
}

// SaveJobs 写入作业记录。
func (d ServerData) SaveJobs(list []job.Job) error {
	out := make([]jobJSON, 0, len(list))
	for _, j := range list {
		out = append(out, jobJSON{
			ID: string(j.ID), Kind: string(j.Kind), Space: j.Space, Target: j.Target,
			State: string(j.State), Reason: j.Reason, Result: j.Result,
			Created: j.Created, Started: j.Started, Finished: j.Finished,
		})
	}
	return writeJSON(d.jobsPath(), out)
}
