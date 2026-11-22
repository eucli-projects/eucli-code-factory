// Package domain 定义体系反馈的纯业务概念与校验规则，不做任何 I/O。
package domain

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Kind 是反馈分类。
type Kind string

const (
	KindPain Kind = "pain" // 流程别扭、卡手
	KindBug  Kind = "bug"  // 报错含糊或疑似体系缺陷
	KindIdea Kind = "idea" // 希望新增或改进的功能
	KindDoc  Kind = "doc"  // 指南或协议存在歧义、缺失
)

// Status 是反馈处理状态。
type Status string

const (
	StatusOpen      Status = "open"
	StatusResolved  Status = "resolved"
	StatusDismissed Status = "dismissed"
)

const (
	maxTitleRunes  = 200
	maxDetailRunes = 4000
	maxNoteRunes   = 1000
)

// Entry 是一条体系反馈记录。
type Entry struct {
	ID            string
	CreatedAt     time.Time
	Kind          Kind
	Title         string
	Detail        string
	Status        Status
	Note          string
	ResolvedAt    *time.Time
	SpaceID       string
	SpaceRoot     string
	Branch        string
	ServerVersion string
}

// ParseKind 校验并规范化反馈分类。
func ParseKind(raw string) (Kind, error) {
	k := Kind(strings.ToLower(strings.TrimSpace(raw)))
	switch k {
	case KindPain, KindBug, KindIdea, KindDoc:
		return k, nil
	default:
		return "", fmt.Errorf("反馈类型 %q 不合法；应为 pain、bug、idea 或 doc", raw)
	}
}

// ParseStatus 校验并规范化反馈状态。
func ParseStatus(raw string) (Status, error) {
	s := Status(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case StatusOpen, StatusResolved, StatusDismissed:
		return s, nil
	default:
		return "", fmt.Errorf("反馈状态 %q 不合法；应为 open、resolved 或 dismissed", raw)
	}
}

// ValidateContent 校验标题与详情。
func ValidateContent(rawTitle, rawDetail string) (title, detail string, err error) {
	title = strings.TrimSpace(rawTitle)
	detail = strings.TrimSpace(rawDetail)
	if title == "" {
		return "", "", fmt.Errorf("反馈标题不能为空")
	}
	if utf8.RuneCountInString(title) > maxTitleRunes {
		return "", "", fmt.Errorf("反馈标题过长，最多 %d 个字符", maxTitleRunes)
	}
	if detail == "" {
		return "", "", fmt.Errorf("反馈详情不能为空；请说明当时想做什么、卡在哪里、希望如何改进")
	}
	if utf8.RuneCountInString(detail) > maxDetailRunes {
		return "", "", fmt.Errorf("反馈详情过长，最多 %d 个字符", maxDetailRunes)
	}
	return title, detail, nil
}

// ValidateNote 校验处理备注。
func ValidateNote(raw string) (string, error) {
	note := strings.TrimSpace(raw)
	if utf8.RuneCountInString(note) > maxNoteRunes {
		return "", fmt.Errorf("处理备注过长，最多 %d 个字符", maxNoteRunes)
	}
	return note, nil
}

// NextID 按已有反馈顺序分配下一个编号（fb-0001 起）。
func NextID(entries []Entry) string {
	maxNum := 0
	for _, e := range entries {
		if suffix, ok := strings.CutPrefix(e.ID, "fb-"); ok {
			if n, err := strconv.Atoi(suffix); err == nil && n > maxNum {
				maxNum = n
			}
		}
	}
	return fmt.Sprintf("fb-%04d", maxNum+1)
}

// Filter 按状态与分类筛选反馈；status 为空或 "all" 时不过滤状态，kind 为空时不过滤分类。
func Filter(entries []Entry, rawStatus, rawKind string) ([]Entry, error) {
	var wantStatus Status
	if s := strings.ToLower(strings.TrimSpace(rawStatus)); s != "" && s != "all" {
		parsed, err := ParseStatus(s)
		if err != nil {
			return nil, err
		}
		wantStatus = parsed
	}
	var wantKind Kind
	if k := strings.TrimSpace(rawKind); k != "" {
		parsed, err := ParseKind(k)
		if err != nil {
			return nil, err
		}
		wantKind = parsed
	}
	out := make([]Entry, 0, len(entries))
	for _, e := range entries {
		if wantStatus != "" && e.Status != wantStatus {
			continue
		}
		if wantKind != "" && e.Kind != wantKind {
			continue
		}
		out = append(out, e)
	}
	return out, nil
}

// UpdateStatus 更新指定编号反馈的处理状态与备注，返回更新后的完整切片与目标记录。
func UpdateStatus(entries []Entry, id string, status Status, note string, now time.Time) ([]Entry, Entry, error) {
	targetID := strings.TrimSpace(id)
	if targetID == "" {
		return nil, Entry{}, fmt.Errorf("反馈编号不能为空")
	}
	if _, err := ParseStatus(string(status)); err != nil {
		return nil, Entry{}, err
	}
	cleanNote, err := ValidateNote(note)
	if err != nil {
		return nil, Entry{}, err
	}
	out := make([]Entry, len(entries))
	copy(out, entries)
	for i := range out {
		if out[i].ID != targetID {
			continue
		}
		out[i].Status = status
		if cleanNote != "" || status == StatusOpen {
			out[i].Note = cleanNote
		}
		if status == StatusOpen {
			out[i].ResolvedAt = nil
		} else {
			ts := now.UTC()
			out[i].ResolvedAt = &ts
		}
		return out, out[i], nil
	}
	return nil, Entry{}, fmt.Errorf("未找到反馈 %q", targetID)
}
