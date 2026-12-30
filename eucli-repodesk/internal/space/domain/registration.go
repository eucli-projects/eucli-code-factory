package domain

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
)

// Kind 描述已登记目录按自动扫描结果归类的形态：单仓库、多仓库目录或纯目录。
type Kind string

const (
	// KindRepo 表示含 1 个独立 Git 仓库的目录（根目录本身为仓库，或子目录中发现唯一独立仓库）。
	KindRepo Kind = "repo"
	// KindMultiRepo 表示根目录非仓库，子目录中发现多个独立 Git 仓库的工作区目录。
	KindMultiRepo Kind = "multi-repo"
	// KindFolder 表示未发现 Git 仓库的普通本地目录。
	KindFolder Kind = "folder"
)

// KindFromRepoCount 按扫描到的独立 Git 仓库数量推导目录形态。
func KindFromRepoCount(count int) Kind {
	switch {
	case count <= 0:
		return KindFolder
	case count == 1:
		return KindRepo
	default:
		return KindMultiRepo
	}
}

// Validate 校验 Kind 是否为已知形态。
func (k Kind) Validate() error {
	switch k {
	case KindRepo, KindMultiRepo, KindFolder:
		return nil
	default:
		return fmt.Errorf("目录形态 %q 不合法：应为 %s、%s 或 %s", k, KindRepo, KindMultiRepo, KindFolder)
	}
}

// DiscoveredRepo 表示在已登记目录内自动扫描并按仓库源去重后发现的一个独立 Git 仓库。
type DiscoveredRepo struct {
	ID   string // 根目录本身为 "."，子目录为以 / 分隔的规范相对路径
	Name string // 展示名称（根目录取目录名，子目录取相对路径）
	Root string // 主工作树绝对路径
}

// ResolveRepo 按 repoID 从已发现的仓库列表中选出目标仓库；repoID 为空时默认取首个仓库。
func ResolveRepo(repos []DiscoveredRepo, repoID string) (DiscoveredRepo, error) {
	if len(repos) == 0 {
		return DiscoveredRepo{}, fmt.Errorf("该目录不含任何 Git 仓库")
	}
	if repoID == "" {
		return repos[0], nil
	}
	for _, r := range repos {
		if r.ID == repoID {
			return r, nil
		}
	}
	ids := make([]string, len(repos))
	for i, r := range repos {
		ids[i] = r.ID
	}
	return DiscoveredRepo{}, fmt.Errorf("子仓库 %q 不存在（可选：%s）", repoID, strings.Join(ids, "、"))
}

// Registration 是服务器中的一条本地目录/仓库登记。
type Registration struct {
	ID         ID
	Root       string
	Kind       Kind   // 探测到的形态；目录暂不可读时为空
	RepoCount  int    // 自动扫描发现的独立 Git 仓库数量
	ModifiedAt int64  // 已登记根目录的修改时间（Unix 毫秒）；目录暂不可读时为 0
	IconSVG    string // 自定义 SVG 图标源码；未设置时为空
}

// PathKey 返回用于比较的路径形式：Windows 上不区分大小写。
func PathKey(p string) string {
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" {
		p = strings.ToLower(p)
	}
	return p
}
