package app

import (
	"time"

	instanceapp "eucli-code-factory/internal/instance/app"
	seed "eucli-code-factory/internal/seed/domain"
	space "eucli-code-factory/internal/space/domain"
)

// Deps 汇集种子用例依赖的外部能力。
type Deps struct {
	Spaces    Spaces
	Manifests Manifests
	Git       Git
	Store     Store
	Steps     *instanceapp.Steps
	Now       func() time.Time
}

// Service 实现种子的更新与查看。
type Service struct {
	d Deps
}

// New 创建种子服务。
func New(d Deps) *Service { return &Service{d: d} }

// SeedInfo 是一份种子的序号与标签。
type SeedInfo struct {
	Number        int       `json:"number"`
	SchemaVersion int       `json:"schemaVersion"`
	SeedVersion   string    `json:"seedVersion,omitempty"`
	Mode          string    `json:"mode"`
	DataDigest    string    `json:"dataDigest"`
	MainCommit    string    `json:"mainCommit"` // 生成时的 main 提交号
	Created       time.Time `json:"created"`
}

func seedInfo(s seed.Seed) SeedInfo {
	return SeedInfo{
		Number:        s.Number,
		SchemaVersion: s.Label.Schema,
		SeedVersion:   s.Label.SeedVersion,
		Mode:          string(s.Label.Mode),
		DataDigest:    s.Label.Digest,
		MainCommit:    s.Label.Commit,
		Created:       s.Label.Time,
	}
}

// List 列出开发空间的全部种子，按序号从小到大排列。
func (s *Service) List(id space.ID) ([]SeedInfo, error) {
	sp, err := s.d.Spaces.Open(id)
	if err != nil {
		return nil, err
	}
	catalog, err := s.d.Store.LoadSeeds(sp.Layout.Shared().Seeds)
	if err != nil {
		return nil, err
	}
	list := []SeedInfo{}
	for _, sd := range catalog.Seeds() {
		list = append(list, seedInfo(sd))
	}
	return list, nil
}
