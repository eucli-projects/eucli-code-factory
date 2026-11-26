package store

import (
	"errors"
	"io/fs"
	"path/filepath"
	"time"

	pr "eucli-code-factory/internal/pr/domain"
	space "eucli-code-factory/internal/space/domain"
)

// PRsFile 是 PR 账本文件名，位于 .eucli-dev-space/registry/。
const PRsFile = "prs.json"

func prsPath(root string) string {
	return filepath.Join(root, space.MarkerDir, space.RegistryDir, PRsFile)
}

type prsFileJSON struct {
	NextSeq int      `json:"nextSeq"`
	Items   []prJSON `json:"items"`
}

type prJSON struct {
	ID          string     `json:"id"`
	Branch      string     `json:"branch"`
	Commit      string     `json:"commit"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Status      string     `json:"status"`
	Note        string     `json:"note,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
	ClosedAt    *time.Time `json:"closedAt,omitempty"`
}

// LoadPRs 读取开发空间内的 PR 账本，并校验其中的全部约束。
// 文件不存在时返回空账本，让没有 prs.json 的老开发空间零迁移即可直接使用。
func (SpaceFiles) LoadPRs(root string) (*pr.Board, error) {
	var j prsFileJSON
	if err := readJSON(prsPath(root), &j); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return pr.NewBoard(), nil
		}
		return nil, err
	}
	s := pr.BoardState{NextSeq: j.NextSeq, Items: make([]pr.PR, 0, len(j.Items))}
	for _, item := range j.Items {
		s.Items = append(s.Items, pr.PR{
			ID:          item.ID,
			Branch:      item.Branch,
			Commit:      item.Commit,
			Title:       item.Title,
			Description: item.Description,
			Status:      pr.Status(item.Status),
			Note:        item.Note,
			CreatedAt:   item.CreatedAt,
			UpdatedAt:   item.UpdatedAt,
			ClosedAt:    item.ClosedAt,
		})
	}
	return pr.RestoreBoard(s)
}

// SavePRs 写入开发空间内的 PR 账本。
func (SpaceFiles) SavePRs(root string, b *pr.Board) error {
	s := b.State()
	j := prsFileJSON{NextSeq: s.NextSeq, Items: make([]prJSON, 0, len(s.Items))}
	for _, item := range s.Items {
		j.Items = append(j.Items, prJSON{
			ID:          item.ID,
			Branch:      item.Branch,
			Commit:      item.Commit,
			Title:       item.Title,
			Description: item.Description,
			Status:      string(item.Status),
			Note:        item.Note,
			CreatedAt:   item.CreatedAt,
			UpdatedAt:   item.UpdatedAt,
			ClosedAt:    item.ClosedAt,
		})
	}
	return writeJSON(prsPath(root), j)
}
