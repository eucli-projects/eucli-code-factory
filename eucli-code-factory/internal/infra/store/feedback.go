package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	feedback "eucli-code-factory/internal/feedback/domain"
)

func (d ServerData) feedbackPath() string { return filepath.Join(d.dir, "feedback.json") }

type feedbackJSON struct {
	ID            string     `json:"id"`
	CreatedAt     time.Time  `json:"createdAt"`
	Kind          string     `json:"kind"`
	Title         string     `json:"title"`
	Detail        string     `json:"detail"`
	Status        string     `json:"status"`
	Note          string     `json:"note,omitempty"`
	ResolvedAt    *time.Time `json:"resolvedAt,omitempty"`
	SpaceID       string     `json:"spaceId,omitempty"`
	SpaceRoot     string     `json:"spaceRoot,omitempty"`
	Branch        string     `json:"branch,omitempty"`
	ServerVersion string     `json:"serverVersion,omitempty"`
}

// LoadFeedback 读取体系反馈记录；尚无记录时返回空列表。
func (d ServerData) LoadFeedback() ([]feedback.Entry, error) {
	var list []feedbackJSON
	if _, err := os.Stat(d.feedbackPath()); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err := readJSON(d.feedbackPath(), &list); err != nil {
		return nil, err
	}
	out := make([]feedback.Entry, 0, len(list))
	for _, f := range list {
		out = append(out, feedback.Entry{
			ID:            f.ID,
			CreatedAt:     f.CreatedAt,
			Kind:          feedback.Kind(f.Kind),
			Title:         f.Title,
			Detail:        f.Detail,
			Status:        feedback.Status(f.Status),
			Note:          f.Note,
			ResolvedAt:    f.ResolvedAt,
			SpaceID:       f.SpaceID,
			SpaceRoot:     f.SpaceRoot,
			Branch:        f.Branch,
			ServerVersion: f.ServerVersion,
		})
	}
	return out, nil
}

// SaveFeedback 写入体系反馈记录。
func (d ServerData) SaveFeedback(list []feedback.Entry) error {
	out := make([]feedbackJSON, 0, len(list))
	for _, f := range list {
		out = append(out, feedbackJSON{
			ID:            f.ID,
			CreatedAt:     f.CreatedAt,
			Kind:          string(f.Kind),
			Title:         f.Title,
			Detail:        f.Detail,
			Status:        string(f.Status),
			Note:          f.Note,
			ResolvedAt:    f.ResolvedAt,
			SpaceID:       f.SpaceID,
			SpaceRoot:     f.SpaceRoot,
			Branch:        f.Branch,
			ServerVersion: f.ServerVersion,
		})
	}
	return writeJSON(d.feedbackPath(), out)
}
