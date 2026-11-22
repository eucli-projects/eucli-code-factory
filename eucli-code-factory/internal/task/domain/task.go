// Package domain 定义管理区任务的纯业务概念、命名校验与顺延编号规则，不做任何 I/O。
package domain

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	slugPattern   = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	namePattern   = regexp.MustCompile(`^([0-9]{3})-([a-z0-9]+(?:-[a-z0-9]+)*)$`)
	numberPattern = regexp.MustCompile(`^([0-9]{3})-`)
)

// Status 是任务目录的状态。
type Status string

const (
	StatusActive   Status = "active"
	StatusArchived Status = "archived"
)

// Name 是规范的任务文件夹名：<三位编号>-<任务名>，如 001-sync-engine。
type Name struct {
	raw    string
	number int
	slug   string
}

// ParseName 校验完整任务名（含三位编号）。
func ParseName(s string) (Name, error) {
	trimmed := strings.TrimSpace(s)
	m := namePattern.FindStringSubmatch(trimmed)
	if m == nil {
		return Name{}, fmt.Errorf("任务名 %q 不合法：应为三位编号加小写英文连字符任务名，如 001-sync-engine", s)
	}
	num, _ := strconv.Atoi(m[1])
	return Name{raw: trimmed, number: num, slug: m[2]}, nil
}

// ValidateSlug 校验不含编号的任务名（slug）。
func ValidateSlug(s string) (string, error) {
	trimmed := strings.TrimSpace(s)
	if !slugPattern.MatchString(trimmed) {
		return "", fmt.Errorf("任务名 %q 不合法：只能包含小写字母、数字和单个连字符（不含编号前缀），如 sync-engine", s)
	}
	return trimmed, nil
}

func (n Name) String() string { return n.raw }
func (n Name) Number() int    { return n.number }
func (n Name) Slug() string   { return n.slug }

// NextName 综合现有进行中与已归档的目录名，顺延分配下一个三位编号的任务名，防止编号撞车。
func NextName(existingDirs []string, rawSlug string) (Name, error) {
	slug, err := ValidateSlug(rawSlug)
	if err != nil {
		return Name{}, err
	}
	maxNum := 0
	for _, dir := range existingDirs {
		if m := numberPattern.FindStringSubmatch(dir); m != nil {
			if n, err := strconv.Atoi(m[1]); err == nil && n > maxNum {
				maxNum = n
			}
		}
	}
	if maxNum >= 999 {
		return Name{}, fmt.Errorf("任务编号已达上限 999，无法继续自动分配")
	}
	nextNum := maxNum + 1
	return Name{
		raw:    fmt.Sprintf("%03d-%s", nextNum, slug),
		number: nextNum,
		slug:   slug,
	}, nil
}

// ParseStatusFilter 解析列表状态过滤参数；空或 "all" 表示不筛选（返回空 Status）。
func ParseStatusFilter(raw string) (Status, error) {
	switch s := strings.ToLower(strings.TrimSpace(raw)); s {
	case "", "all":
		return "", nil
	case string(StatusActive):
		return StatusActive, nil
	case string(StatusArchived):
		return StatusArchived, nil
	default:
		return "", fmt.Errorf("任务状态筛选 %q 不合法；应为 active、archived 或 all", raw)
	}
}

// Info 描述一个任务目录的只读摘要。
type Info struct {
	Name           string
	Number         int
	Status         Status
	Path           string
	ActiveBranches []string
}

// SortInfos 按编号递增（同号按名称）排列任务列表。
func SortInfos(items []Info) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].Number != items[j].Number {
			return items[i].Number < items[j].Number
		}
		return items[i].Name < items[j].Name
	})
}
