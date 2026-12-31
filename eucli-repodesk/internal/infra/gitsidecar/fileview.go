package gitsidecar

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"path"
	"time"

	fileview "eucli-repodesk/internal/fileview/domain"
)

// TreeReader 经 eucli-rdd-gitview 子进程实现未检出分支的只读目录树与单文件快照读取。
type TreeReader struct {
	Client *Client
}

type wireTreeEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Kind string `json:"kind"`
	Size *int64 `json:"size"`
}

type wireBlobOutcome struct {
	Path            string      `json:"path"`
	EntryKind       string      `json:"entryKind"`
	Size            *int64      `json:"size"`
	LinkTarget      string      `json:"linkTarget"`
	SubmoduleCommit string      `json:"submoduleCommit"`
	Content         wireContent `json:"content"`
}

// ListTree 调用子进程 tree 方法，列举指定提交树下 relPath 目录的直接子项。
func (r TreeReader) ListTree(ctx context.Context, worktree, commit, relPath string) ([]fileview.Entry, error) {
	var out struct {
		Path    string          `json:"path"`
		Entries []wireTreeEntry `json:"entries"`
	}
	params := map[string]any{"worktree": worktree, "commit": commit, "path": relPath}
	if err := r.Client.Call(ctx, "tree", params, &out); err != nil {
		return nil, err
	}
	entries := make([]fileview.Entry, 0, len(out.Entries))
	for _, item := range out.Entries {
		kind, ok := treeEntryKinds[item.Kind]
		if !ok {
			return nil, fmt.Errorf("Git 视图子进程返回了未知的目录条目种类 %q", item.Kind)
		}
		entries = append(entries, fileview.Entry{
			Name: item.Name,
			Path: item.Path,
			Kind: kind,
			Size: item.Size,
		})
	}
	return entries, nil
}

// ReadBlob 调用子进程 blob 方法，读取指定提交树下 relPath 处的单文件快照。
func (r TreeReader) ReadBlob(ctx context.Context, worktree, commit, relPath string) (fileview.FilePreview, error) {
	var out wireBlobOutcome
	params := map[string]any{"worktree": worktree, "commit": commit, "path": relPath}
	if err := r.Client.Call(ctx, "blob", params, &out); err != nil {
		return fileview.FilePreview{}, err
	}
	entryKind, ok := previewEntryKinds[out.EntryKind]
	if !ok {
		return fileview.FilePreview{}, fmt.Errorf("Git 视图子进程返回了未知的预览条目种类 %q", out.EntryKind)
	}
	c, err := fileViewContent(out.Content)
	if err != nil {
		return fileview.FilePreview{}, err
	}
	return fileview.FilePreview{
		Path:            out.Path,
		EntryKind:       entryKind,
		Size:            out.Size,
		LinkTarget:      out.LinkTarget,
		SubmoduleCommit: out.SubmoduleCommit,
		Content:         c,
	}, nil
}

type bytesReadSeekCloser struct {
	*bytes.Reader
}

func (bytesReadSeekCloser) Close() error { return nil }

// ReadRawBlob 调用子进程 blob_raw 方法，读取指定提交树下 relPath 的原始字节用于图片/视频内联预览。
func (r TreeReader) ReadRawBlob(ctx context.Context, worktree, commit, relPath string) (fileview.RawFile, error) {
	var out struct {
		Path   string `json:"path"`
		Size   int64  `json:"size"`
		Base64 string `json:"base64"`
	}
	params := map[string]any{"worktree": worktree, "commit": commit, "path": relPath}
	if err := r.Client.Call(ctx, "blob_raw", params, &out); err != nil {
		return fileview.RawFile{}, err
	}
	data, err := base64.StdEncoding.DecodeString(out.Base64)
	if err != nil {
		return fileview.RawFile{}, fmt.Errorf("解码 Git 快照原始字节失败：%w", err)
	}
	mime, _ := fileview.MediaMIMEForPath(out.Path)
	return fileview.RawFile{
		Reader:      bytesReadSeekCloser{bytes.NewReader(data)},
		Name:        path.Base(out.Path),
		Size:        int64(len(data)),
		ModTime:     time.Time{},
		ContentType: mime,
	}, nil
}

var treeEntryKinds = map[string]fileview.EntryKind{
	"dir":       fileview.EntryDir,
	"file":      fileview.EntryFile,
	"symlink":   fileview.EntrySymlink,
	"submodule": fileview.EntrySubmodule,
}

var previewEntryKinds = map[string]fileview.PreviewEntryKind{
	"file":      fileview.PreviewFile,
	"symlink":   fileview.PreviewSymlink,
	"submodule": fileview.PreviewSubmodule,
	"missing":   fileview.PreviewMissing,
}

var fileContentKinds = map[string]fileview.ContentKind{
	"absent":   fileview.ContentAbsent,
	"text":     fileview.ContentText,
	"binary":   fileview.ContentBinary,
	"tooLarge": fileview.ContentTooLarge,
}

func fileViewContent(in wireContent) (fileview.Content, error) {
	kind, ok := fileContentKinds[in.Kind]
	if !ok {
		return fileview.Content{}, fmt.Errorf("Git 视图子进程返回了未知的文件内容种类 %q", in.Kind)
	}
	return fileview.Content{Kind: kind, Text: in.Text, Size: in.Size}, nil
}
