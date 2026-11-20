package domain

import (
	"path/filepath"
	"runtime"
	"strings"
)

// IntegrationBranch 是合并测试分支的名称。
const IntegrationBranch = "integration"

// LockFile 是服务器接管开发空间时持有的锁文件，位于 .eucli-dev-space/。
const LockFile = "lock"

// Registration 是服务器中的一条开发空间登记。
type Registration struct {
	ID   ID
	Root string
}

// PathKey 返回用于比较的路径形式：Windows 上不区分大小写。
func PathKey(p string) string {
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" {
		p = strings.ToLower(p)
	}
	return p
}

// RepoNameFromSource 从仓库地址或本地路径得到仓库名。
func RepoNameFromSource(source string) (string, error) {
	s := strings.TrimRight(strings.TrimSpace(source), `/\`)
	s = strings.TrimSuffix(s, ".git")
	if i := strings.LastIndexAny(s, `/\:`); i >= 0 {
		s = s[i+1:]
	}
	if reason := checkRepoName(s); reason != "" {
		return "", &FieldError{Field: "仓库名", Reason: "无法从 " + source + " 得到合法的仓库名 " + s + "：" + reason}
	}
	return s, nil
}
