// Package domain 定义目录树与文件预览的业务概念、路径防线、忽略目录规则与确定性排序。
// 只做纯计算，不做任何 I/O。
package domain

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

// MaxPreviewBytes 是单文件文本预览的最大字节数（2 MiB）；超过时只返回大小，不读正文。
const MaxPreviewBytes int64 = 2 * 1024 * 1024

// BinaryProbeBytes 与 Git 保持一致：检查前 8000 字节内是否存在 NUL 来判定二进制文件。
const BinaryProbeBytes = 8000

// Scope 指定浏览目录树与文件时的根范围：已登记空间根目录，或某个具体分支/工作树目标。
type Scope string

const (
	ScopeSpace  Scope = "space"
	ScopeTarget Scope = "target"
)

// SourceKind 标明目录树或文件内容的真实来源：实时磁盘或 Git 提交树快照。
type SourceKind string

const (
	SourceDisk SourceKind = "disk"
	SourceGit  SourceKind = "git"
)

// EntryKind 是目录树条目的种类。
type EntryKind string

const (
	EntryDir       EntryKind = "dir"
	EntryFile      EntryKind = "file"
	EntrySymlink   EntryKind = "symlink"
	EntrySubmodule EntryKind = "submodule"
)

// PreviewEntryKind 是单文件预览结果的条目种类。
type PreviewEntryKind string

const (
	PreviewFile      PreviewEntryKind = "file"
	PreviewSymlink   PreviewEntryKind = "symlink"
	PreviewSubmodule PreviewEntryKind = "submodule"
	PreviewMissing   PreviewEntryKind = "missing"
)

// ContentKind 是文件内容的分类。
type ContentKind string

const (
	ContentAbsent   ContentKind = "absent"
	ContentText     ContentKind = "text"
	ContentBinary   ContentKind = "binary"
	ContentTooLarge ContentKind = "tooLarge"
)

// Content 是文件内容分类结果：只有 Text 带正文，Binary 与 TooLarge 只带字节数。
type Content struct {
	Kind ContentKind
	Text string
	Size int64
}

// Entry 是目录树中的一条直接子项。
type Entry struct {
	Name    string
	Path    string
	Kind    EntryKind
	Size    *int64
	Ignored bool
}

// TreeListing 是某一目录的直接子项列举结果。
type TreeListing struct {
	Scope              Scope
	Repo               string
	Target             string
	Source             SourceKind
	Commit             string
	Path               string
	IncludeIgnored     bool
	HiddenIgnoredCount int
	Entries            []Entry
}

// FilePreview 是单个路径的预览结果。
type FilePreview struct {
	Scope           Scope
	Repo            string
	Target          string
	Source          SourceKind
	Commit          string
	Path            string
	EntryKind       PreviewEntryKind
	Size            *int64
	ContentHash     string
	LinkTarget      string
	SubmoduleCommit string
	Content         Content
}

// SaveStatus 表示保存文件的领域终态：成功落盘，或与磁盘最新版本发生冲突。
type SaveStatus string

const (
	SaveStatusSaved    SaveStatus = "saved"
	SaveStatusConflict SaveStatus = "conflict"
)

// ConflictDiskState 描述保存冲突时磁盘上的真实状态。
type ConflictDiskState string

const (
	ConflictDiskModified ConflictDiskState = "diskModified"
	ConflictDiskDeleted  ConflictDiskState = "diskDeleted"
	ConflictDiskBinary   ConflictDiskState = "diskBinary"
	ConflictDiskTooLarge ConflictDiskState = "diskTooLarge"
)

// SaveConflict 携带冲突发生时磁盘上的最新快照，供用户与本地未保存草稿对比二选一。
type SaveConflict struct {
	DiskState   ConflictDiskState
	DiskContent string
	DiskHash    string
	DiskSize    *int64
}

// SaveOutcome 是保存文件的显式结果模型：要么成功并返回最新 FilePreview，要么冲突并返回磁盘现状。
type SaveOutcome struct {
	Status   SaveStatus
	File     *FilePreview
	Conflict *SaveConflict
}

// SaveRequest 是保存实时磁盘文本文件的输入契约。
type SaveRequest struct {
	Scope        Scope
	Repo         string
	Target       string
	Path         string
	Content      string
	ExpectedHash string
	Force        bool
}

// Target 是文件视图所需的分支/工作树目标描述。
type Target struct {
	Name       string
	Worktree   string
	Main       bool
	CheckedOut bool
	Head       string
	Problem    string
}

// SpaceLocation 是已登记目录的位置与选定子仓库的全部可查看目标。
type SpaceLocation struct {
	Root     string
	RepoID   string
	RepoRoot string
	Targets  []Target
}

// defaultIgnoredDirs 是默认折叠的常见忽略/构建产物目录名集合（单一事实源）。
// 注意：worktrees 与 .worktrees 属于多分支工作树容器，严禁纳入默认折叠清单。
var defaultIgnoredDirs = map[string]struct{}{
	".git":          {},
	"node_modules":  {},
	"target":        {},
	"dist":          {},
	"build":         {},
	"out":           {},
	".next":         {},
	".nuxt":         {},
	".turbo":        {},
	".cache":        {},
	".parcel-cache": {},
	".vite":         {},
	".svelte-kit":   {},
	".venv":         {},
	"venv":          {},
	"__pycache__":   {},
	".pytest_cache": {},
	".mypy_cache":   {},
	".ruff_cache":   {},
	".tox":          {},
	".gradle":       {},
	"coverage":      {},
	".nyc_output":   {},
	"vendor":        {},
}

// ValidateScope 校验 scope 与 target 的组合：
// scope=space 时不允许传 target；scope=target 时必须传非空 target。
func ValidateScope(scope Scope, target string) error {
	switch scope {
	case ScopeSpace:
		if target != "" {
			return fmt.Errorf("scope 为 space 时不接受 target")
		}
		return nil
	case ScopeTarget:
		if target == "" {
			return fmt.Errorf("scope 为 target 时必须提供 target")
		}
		return nil
	default:
		return fmt.Errorf("scope %q 不合法：应为 space 或 target", scope)
	}
}

// CleanRelPath 校验并返回以 / 分隔的规范相对路径。
// allowEmpty 为 true 时允许空字符串（表示根目录）；拒绝 NUL、反斜杠、盘符冒号、绝对路径以及空段、. 或 ..。
func CleanRelPath(raw string, allowEmpty bool) (string, error) {
	if raw == "" {
		if allowEmpty {
			return "", nil
		}
		return "", fmt.Errorf("文件路径不能为空")
	}
	if strings.ContainsRune(raw, 0) || strings.Contains(raw, "\\") || strings.HasPrefix(raw, "/") || strings.Contains(raw, ":") {
		return "", fmt.Errorf("文件路径 %q 不合法：应为以 / 分隔的相对路径", raw)
	}
	for _, seg := range strings.Split(raw, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("文件路径 %q 不合法：含有空段、. 或 ..", raw)
		}
	}
	return raw, nil
}

// IsDefaultIgnored 判断目录名是否属于默认折叠的常见忽略/构建产物目录。
func IsDefaultIgnored(name string) bool {
	_, ok := defaultIgnoredDirs[name]
	return ok
}

// IsIgnoredEntry 判断目录树条目是否应被默认折叠：
// .git（含主仓库目录与关联工作树的 .git 指针文件）以及属于默认忽略清单的目录均视为忽略条目；
// 普通文件不会因与构建目录重名而被误隐藏。
func IsIgnoredEntry(name string, kind EntryKind) bool {
	if name == ".git" {
		return true
	}
	if kind != EntryDir {
		return false
	}
	return IsDefaultIgnored(name)
}

// FilterAndSortEntries 对目录条目统一标注忽略状态、按 includeIgnored 过滤并统计折叠数量，
// 最后按「目录在前、不区分大小写名称升序、精确名称兜底」稳定排序。
func FilterAndSortEntries(entries []Entry, includeIgnored bool) ([]Entry, int) {
	filtered := make([]Entry, 0, len(entries))
	hiddenCount := 0
	for _, item := range entries {
		ignored := IsIgnoredEntry(item.Name, item.Kind)
		if ignored && !includeIgnored {
			hiddenCount++
			continue
		}
		item.Ignored = ignored
		filtered = append(filtered, item)
	}
	sort.Slice(filtered, func(i, j int) bool {
		a, b := filtered[i], filtered[j]
		aDir := a.Kind == EntryDir
		bDir := b.Kind == EntryDir
		if aDir != bDir {
			return aDir
		}
		al, bl := strings.ToLower(a.Name), strings.ToLower(b.Name)
		if al != bl {
			return al < bl
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		if a.Kind != b.Kind {
			return entryKindRank(a.Kind) < entryKindRank(b.Kind)
		}
		return a.Path < b.Path
	})
	return filtered, hiddenCount
}

func entryKindRank(kind EntryKind) int {
	switch kind {
	case EntryDir:
		return 0
	case EntryFile:
		return 1
	case EntrySymlink:
		return 2
	case EntrySubmodule:
		return 3
	default:
		return 4
	}
}

// ClassifyContent 把已读取的文件字节归类为文本、二进制或过大，确保非法 UTF-8 字节被安全替换为 U+FFFD。
func ClassifyContent(data []byte) Content {
	size := int64(len(data))
	if size > MaxPreviewBytes {
		return Content{Kind: ContentTooLarge, Size: size}
	}
	probe := data
	if len(probe) > BinaryProbeBytes {
		probe = probe[:BinaryProbeBytes]
	}
	if bytes.IndexByte(probe, 0) >= 0 {
		return Content{Kind: ContentBinary, Size: size}
	}
	return Content{Kind: ContentText, Text: strings.ToValidUTF8(string(data), "\uFFFD"), Size: size}
}

// HashBytes 计算文件原始字节的 SHA-256 小写十六进制指纹，作为乐观并发冲突检测的单一事实源。
func HashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// ValidateWritablePath 校验待写入路径：必须满足 CleanRelPath，且严禁写入任何 .git 内部元数据路径。
func ValidateWritablePath(raw string) (string, error) {
	cleaned, err := CleanRelPath(raw, false)
	if err != nil {
		return "", err
	}
	for _, seg := range strings.Split(cleaned, "/") {
		if seg == ".git" {
			return "", fmt.Errorf("拒绝写入 Git 内部目录 .git 下的路径 %q", cleaned)
		}
	}
	return cleaned, nil
}

// ValidateSaveContent 校验待保存文本正文：不超过 2 MiB 且不含 NUL 字节，避免把二进制数据写入文本接口。
func ValidateSaveContent(content string) ([]byte, error) {
	if int64(len(content)) > MaxPreviewBytes {
		return nil, fmt.Errorf("文件内容超过 %d 字节上限，拒绝保存", MaxPreviewBytes)
	}
	if strings.IndexByte(content, 0) >= 0 {
		return nil, fmt.Errorf("文件内容包含空字节（NUL），不能按文本保存")
	}
	return []byte(content), nil
}

// ValidateSavePrecondition 校验并发保护前提：非强制保存时必须提供合法的 64 位小写 SHA-256 指纹。
func ValidateSavePrecondition(expectedHash string, force bool) error {
	if force {
		return nil
	}
	if len(expectedHash) != sha256.Size*2 {
		return fmt.Errorf("缺少或非法的 expectedHash：非强制保存必须携带原文件 SHA-256 指纹")
	}
	for i := 0; i < len(expectedHash); i++ {
		c := expectedHash[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')
		if !isHex {
			return fmt.Errorf("expectedHash %q 不是合法的小写十六进制 SHA-256 指纹", expectedHash)
		}
	}
	return nil
}

// FindTarget 按名称精确查找目标。
func FindTarget(targets []Target, name string) (Target, error) {
	for _, t := range targets {
		if t.Name == name {
			return t, nil
		}
	}
	return Target{}, fmt.Errorf("目标 %q 不存在：只能查看该仓库的本地分支与工作树", name)
}
