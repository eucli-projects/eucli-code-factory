package gitsidecar

import (
	"context"
	"fmt"

	gitview "eucli-code-factory/internal/gitview/domain"
)

// Reader 经子进程实现 Git 视图的读取能力，把子进程的消息形状映射为领域类型。
type Reader struct {
	Client *Client
}

type wireCommit struct {
	ID      string   `json:"id"`
	Parents []string `json:"parents"`
	Author  string   `json:"author"`
	Email   string   `json:"email"`
	Time    int64    `json:"time"`
	Summary string   `json:"summary"`
}

type wireStats struct {
	Added   int `json:"added"`
	Removed int `json:"removed"`
}

type wireChange struct {
	Path    string     `json:"path"`
	OldPath string     `json:"oldPath"`
	Kind    string     `json:"kind"`
	Stats   *wireStats `json:"stats"`
	Binary  bool       `json:"binary"`
}

type wireContent struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
	Size int64  `json:"size"`
}

func (r Reader) Log(ctx context.Context, worktree string, tips []string, skip, limit int) (gitview.LogPage, error) {
	var out struct {
		Commits []wireCommit `json:"commits"`
		HasMore bool         `json:"hasMore"`
	}
	params := map[string]any{"worktree": worktree, "tips": tips, "skip": skip, "limit": limit}
	if err := r.Client.Call(ctx, "log", params, &out); err != nil {
		return gitview.LogPage{}, err
	}
	page := gitview.LogPage{Commits: make([]gitview.Commit, 0, len(out.Commits)), HasMore: out.HasMore}
	for _, c := range out.Commits {
		page.Commits = append(page.Commits, gitview.Commit{ID: c.ID, Parents: c.Parents, Author: c.Author,
			Email: c.Email, Time: c.Time, Summary: c.Summary})
	}
	return page, nil
}

func (r Reader) Commit(ctx context.Context, worktree, commit string) (gitview.CommitDetail, error) {
	var out struct {
		wireCommit
		Message string       `json:"message"`
		Files   []wireChange `json:"files"`
	}
	if err := r.Client.Call(ctx, "commit", map[string]any{"worktree": worktree, "commit": commit}, &out); err != nil {
		return gitview.CommitDetail{}, err
	}
	files, err := changes(out.Files)
	if err != nil {
		return gitview.CommitDetail{}, err
	}
	return gitview.CommitDetail{ID: out.ID, Parents: out.Parents, Author: out.Author, Email: out.Email,
		Time: out.Time, Message: out.Message, Files: files}, nil
}

func (r Reader) Status(ctx context.Context, worktree string) (gitview.WorktreeStatus, error) {
	var out struct {
		Head     string       `json:"head"`
		Staged   []wireChange `json:"staged"`
		Unstaged []wireChange `json:"unstaged"`
	}
	if err := r.Client.Call(ctx, "status", map[string]any{"worktree": worktree}, &out); err != nil {
		return gitview.WorktreeStatus{}, err
	}
	staged, err := changes(out.Staged)
	if err != nil {
		return gitview.WorktreeStatus{}, err
	}
	unstaged, err := changes(out.Unstaged)
	if err != nil {
		return gitview.WorktreeStatus{}, err
	}
	return gitview.WorktreeStatus{Head: out.Head, Staged: staged, Unstaged: unstaged}, nil
}

func (r Reader) File(ctx context.Context, worktree string, q gitview.FileQuery) (gitview.FilePair, error) {
	params := scopeParams(worktree, q.Scope)
	params["path"] = q.Path
	if q.OldPath != "" {
		params["oldPath"] = q.OldPath
	}
	var out struct {
		Before wireContent `json:"before"`
		After  wireContent `json:"after"`
	}
	if err := r.Client.Call(ctx, "file", params, &out); err != nil {
		return gitview.FilePair{}, err
	}
	before, err := content(out.Before)
	if err != nil {
		return gitview.FilePair{}, err
	}
	after, err := content(out.After)
	if err != nil {
		return gitview.FilePair{}, err
	}
	return gitview.FilePair{Before: before, After: after}, nil
}

// Files 一次取多个文件的内容：范围参数只传一次，文件清单随请求带上。
func (r Reader) Files(ctx context.Context, worktree string, q gitview.FilesQuery) ([]gitview.FileContent, error) {
	items := make([]map[string]string, 0, len(q.Items))
	for _, item := range q.Items {
		entry := map[string]string{"path": item.Path}
		if item.OldPath != "" {
			entry["oldPath"] = item.OldPath
		}
		items = append(items, entry)
	}
	params := scopeParams(worktree, q.Scope)
	params["items"] = items
	var out struct {
		Files []struct {
			Path   string       `json:"path"`
			Before *wireContent `json:"before"`
			After  *wireContent `json:"after"`
			Error  string       `json:"error"`
		} `json:"files"`
	}
	if err := r.Client.Call(ctx, "files", params, &out); err != nil {
		return nil, err
	}
	result := make([]gitview.FileContent, 0, len(out.Files))
	for _, f := range out.Files {
		item := gitview.FileContent{Path: f.Path, Error: f.Error}
		if f.Error == "" {
			before, err := content(*f.Before)
			if err != nil {
				return nil, err
			}
			after, err := content(*f.After)
			if err != nil {
				return nil, err
			}
			item.Before, item.After = before, after
		}
		result = append(result, item)
	}
	return result, nil
}

// scopeParams 把范围参数转成请求字段：单个与批量共用。
func scopeParams(worktree string, scope gitview.FileScope) map[string]any {
	params := map[string]any{"worktree": worktree, "side": string(scope.Side)}
	if scope.Commit != "" {
		params["commit"] = scope.Commit
	}
	return params
}

var changeKinds = map[string]gitview.ChangeKind{
	"added": gitview.Added, "deleted": gitview.Deleted, "modified": gitview.Modified, "renamed": gitview.Renamed,
	"copied": gitview.Copied, "typeChanged": gitview.TypeChanged, "conflicted": gitview.Conflicted,
}

func changes(in []wireChange) ([]gitview.FileChange, error) {
	out := make([]gitview.FileChange, 0, len(in))
	for _, c := range in {
		kind, ok := changeKinds[c.Kind]
		if !ok {
			return nil, fmt.Errorf("Git 视图子进程返回了未知的改动种类 %q", c.Kind)
		}
		fc := gitview.FileChange{Path: c.Path, OldPath: c.OldPath, Kind: kind, Binary: c.Binary}
		if c.Stats != nil {
			fc.Stats = &gitview.LineStats{Added: c.Stats.Added, Removed: c.Stats.Removed}
		}
		out = append(out, fc)
	}
	return out, nil
}

var contentKinds = map[string]gitview.ContentKind{
	"absent": gitview.Absent, "text": gitview.Text, "binary": gitview.Binary, "tooLarge": gitview.TooLarge,
}

func content(in wireContent) (gitview.Content, error) {
	kind, ok := contentKinds[in.Kind]
	if !ok {
		return gitview.Content{}, fmt.Errorf("Git 视图子进程返回了未知的内容种类 %q", in.Kind)
	}
	return gitview.Content{Kind: kind, Text: in.Text, Size: in.Size}, nil
}
