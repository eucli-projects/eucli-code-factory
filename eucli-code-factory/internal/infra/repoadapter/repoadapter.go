// Package repoadapter 读写源码仓库中与适配器相关的文件：从某个提交或工作树读取文件、解析适配器清单、
// 把改写结果写入工作树。
package repoadapter

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	adapter "eucli-code-factory/internal/adapter/domain"
	"eucli-code-factory/internal/infra/tomlfile"
)

// Git 是从提交中读取文件所需的 git 能力。
type Git interface {
	ShowFile(ctx context.Context, repo, commit, path string) ([]byte, bool, error)
}

// Repo 读写源码仓库中的适配器相关文件。
type Repo struct {
	Git Git
}

type manifestTOML struct {
	Contract int `toml:"contract"`
	Render   []struct {
		Template string `toml:"template"`
		Target   string `toml:"target"`
	} `toml:"render"`
	Replace []struct {
		File  string `toml:"file"`
		Match string `toml:"match"`
		Value string `toml:"value"`
	} `toml:"replace"`
}

// ParseManifest 解析并校验适配器清单。先只读契约版本：版本不被支持时，其余内容按旧格式写成，
// 严格解析只会报一堆无关的未知键，因此直接按版本报错。
func (Repo) ParseManifest(data []byte, source string) (adapter.Manifest, error) {
	var head struct {
		Contract int `toml:"contract"`
	}
	if err := tomlfile.DecodeLoose(data, source, &head); err != nil {
		return adapter.Manifest{}, err
	}
	if err := adapter.CheckContract(head.Contract); err != nil {
		return adapter.Manifest{}, fmt.Errorf("%s：%w", source, err)
	}
	var t manifestTOML
	if err := tomlfile.Decode(data, source, &t); err != nil {
		return adapter.Manifest{}, err
	}
	in := adapter.ManifestInput{Contract: t.Contract}
	for _, r := range t.Render {
		in.Render = append(in.Render, adapter.RenderInput{Template: r.Template, Target: r.Target})
	}
	for _, r := range t.Replace {
		in.Replace = append(in.Replace, adapter.ReplaceInput{File: r.File, Match: r.Match, Value: r.Value})
	}
	m, err := adapter.NewManifest(in)
	if err != nil {
		return adapter.Manifest{}, fmt.Errorf("%s：%w", source, err)
	}
	return m, nil
}

// ReadAtCommit 读取 repo 中提交 commit 里的文件 rel（以 / 分隔）；文件不存在时返回 false。
func (r Repo) ReadAtCommit(ctx context.Context, repo, commit, rel string) ([]byte, bool, error) {
	return r.Git.ShowFile(ctx, repo, commit, rel)
}

// ReadInWorktree 读取工作树中的文件 rel（以 / 分隔）；文件不存在时返回 false。
func (Repo) ReadInWorktree(dir, rel string) ([]byte, bool, error) {
	path := filepath.Join(dir, filepath.FromSlash(rel))
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("读取 %s 失败：%w", path, err)
	}
	return data, true, nil
}

// Write 把改写结果写入工作树 dir：每个文件先写临时文件再改名，必要时创建上级目录。
func (Repo) Write(dir string, writes []adapter.Write) error {
	for _, w := range writes {
		path := filepath.Join(dir, filepath.FromSlash(w.Path))
		if err := writeAtomic(path, w.Content); err != nil {
			return err
		}
	}
	return nil
}

func writeAtomic(path string, data []byte) error {
	parent := filepath.Dir(path)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return fmt.Errorf("创建目录 %s 失败：%w", parent, err)
	}
	tmp, err := os.CreateTemp(parent, filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("创建临时文件失败：%w", err)
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("写入 %s 失败：%w", path, err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("写入 %s 失败：%w", path, err)
	}
	return nil
}
