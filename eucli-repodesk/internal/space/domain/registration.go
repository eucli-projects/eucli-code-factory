package domain

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
)

// Kind 描述已登记目录的形态：多分支开发空间、普通本地 Git 仓库或普通本地文件夹。
type Kind string

const (
	// KindDevSpace 表示 xxx-dev-space 多分支并行开发目录布局。
	KindDevSpace Kind = "dev-space"
	// KindRepo 表示直接登记的普通本地 Git 仓库。
	KindRepo Kind = "repo"
	// KindFolder 表示不含 Git 仓库的普通本地文件夹。
	KindFolder Kind = "folder"
)

// Validate 校验 Kind 是否为已知形态。
func (k Kind) Validate() error {
	switch k {
	case KindDevSpace, KindRepo, KindFolder:
		return nil
	default:
		return fmt.Errorf("目录形态 %q 不合法：应为 %s、%s 或 %s", k, KindDevSpace, KindRepo, KindFolder)
	}
}

// Registration 是服务器中的一条仓库/开发空间登记。
type Registration struct {
	ID         ID
	Root       string
	Kind       Kind   // 探测到的形态；目录暂不可读时为空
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
