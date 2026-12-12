// Package domain 定义 PR 的纯业务概念与规则：编号、字段校验、唯一性约束与状态机，不做任何 I/O。
package domain

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	branch "eucli-code-factory/internal/branch/domain"
)

// Status 是 PR 的状态。
type Status string

const (
	StatusOpen   Status = "open"
	StatusMerged Status = "merged"
	StatusClosed Status = "closed"
)

// 各字段的字符数上限，按 Unicode 码点计。
const (
	MaxTitleRunes       = 200
	MaxDescriptionRunes = 16000
	MaxNoteRunes        = 2000
)

var idPattern = regexp.MustCompile(`^pr-([0-9]{3,})$`)

// PR 是 PR 记录的核心字段；分支的实时动态信息由应用层补充，不属于持久化内容。
type PR struct {
	ID          string
	Branch      string
	Commit      string
	Title       string
	Description string
	Status      Status
	Note        string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	ClosedAt    *time.Time
}

// Filter 是列表筛选条件。
type Filter struct {
	Status string // 空视为 open；合法值为 open、merged、closed 或 all
	Branch string // 可选，非空时精确匹配 PR 的分支
}

// BoardState 是 PR 账本的持久化形态。
type BoardState struct {
	NextSeq int
	Items   []PR
}

// UpdateInput 是更新 PR 的输入，nil 表示不修改对应字段。
type UpdateInput struct {
	Title       *string
	Description *string
	Commit      *string
	Status      *Status
	Note        *string
}

// ParseID 校验 PR 编号，返回规范形式与序号。
func ParseID(raw string) (string, int, error) {
	m := idPattern.FindStringSubmatch(strings.ToLower(strings.TrimSpace(raw)))
	if m == nil {
		return "", 0, fmt.Errorf("PR 编号 %q 不合法：应为 pr- 加至少 3 位数字，如 pr-001", raw)
	}
	seq, err := strconv.Atoi(m[1])
	if err != nil {
		return "", 0, fmt.Errorf("PR 编号 %q 不合法：序号超出范围", raw)
	}
	if seq < 1 {
		return "", 0, fmt.Errorf("PR 编号 %q 不合法：序号应不小于 1", raw)
	}
	return FormatID(seq), seq, nil
}

// FormatID 返回序号对应的 PR 编号，如 1 → pr-001。
func FormatID(seq int) string { return fmt.Sprintf("pr-%03d", seq) }

// ValidateTitle 校验并规范化 PR 标题。
func ValidateTitle(raw string) (string, error) {
	title := strings.TrimSpace(raw)
	if title == "" {
		return "", fmt.Errorf("PR 标题不能为空")
	}
	if utf8.RuneCountInString(title) > MaxTitleRunes {
		return "", fmt.Errorf("PR 标题过长：最多 %d 个字符", MaxTitleRunes)
	}
	return title, nil
}

// ValidateDescription 校验并规范化 PR 描述。
func ValidateDescription(raw string) (string, error) {
	description := strings.TrimSpace(raw)
	if description == "" {
		return "", fmt.Errorf("PR 描述不能为空")
	}
	if utf8.RuneCountInString(description) > MaxDescriptionRunes {
		return "", fmt.Errorf("PR 描述过长：最多 %d 个字符", MaxDescriptionRunes)
	}
	return description, nil
}

// ValidateNote 校验并规范化备注；备注可以为空。
func ValidateNote(raw string) (string, error) {
	note := strings.TrimSpace(raw)
	if utf8.RuneCountInString(note) > MaxNoteRunes {
		return "", fmt.Errorf("备注过长：最多 %d 个字符", MaxNoteRunes)
	}
	return note, nil
}

// ParseStatus 校验并规范化 PR 状态。
func ParseStatus(raw string) (Status, error) {
	switch status := Status(strings.ToLower(strings.TrimSpace(raw))); status {
	case StatusOpen, StatusMerged, StatusClosed:
		return status, nil
	default:
		return "", fmt.Errorf("PR 状态 %q 不合法：应为 open、merged 或 closed", raw)
	}
}

// ParseStatusFilter 校验并规范化列表的状态筛选条件，空字符串视为 open。
func ParseStatusFilter(raw string) (string, error) {
	switch filter := strings.ToLower(strings.TrimSpace(raw)); filter {
	case "":
		return string(StatusOpen), nil
	case "open", "merged", "closed", "all":
		return filter, nil
	default:
		return "", fmt.Errorf("PR 状态筛选 %q 不合法：应为 open、merged、closed 或 all", raw)
	}
}

// Board 是一个开发空间内全部 PR 的聚合，维护编号分配与唯一性约束。
type Board struct {
	nextSeq int
	items   []PR
}

// NewBoard 返回空的 PR 账本，下一个编号从 pr-001 开始。
func NewBoard() *Board { return &Board{nextSeq: 1, items: []PR{}} }

// RestoreBoard 从持久化形态恢复 PR 账本，并校验其中的全部约束。
func RestoreBoard(s BoardState) (*Board, error) {
	if s.NextSeq < 1 {
		return nil, fmt.Errorf("PR 账本损坏：nextSeq 应不小于 1")
	}
	b := &Board{nextSeq: s.NextSeq, items: make([]PR, 0, len(s.Items))}
	ids := make(map[string]bool, len(s.Items))
	openBranches := map[string]string{}
	for _, item := range s.Items {
		id, seq, err := ParseID(item.ID)
		if err != nil {
			return nil, fmt.Errorf("PR 账本损坏：%w", err)
		}
		if ids[id] {
			return nil, fmt.Errorf("PR 账本损坏：编号 %s 重复", id)
		}
		if seq >= s.NextSeq {
			return nil, fmt.Errorf("PR 账本损坏：%s 的序号不小于 nextSeq %d", id, s.NextSeq)
		}
		if _, err := branch.ParseName(item.Branch); err != nil {
			return nil, fmt.Errorf("PR 账本损坏：%s：%w", id, err)
		}
		if err := branch.ValidateCommit(item.Commit); err != nil {
			return nil, fmt.Errorf("PR 账本损坏：%s：%w", id, err)
		}
		title, err := ValidateTitle(item.Title)
		if err != nil {
			return nil, fmt.Errorf("PR 账本损坏：%s：%w", id, err)
		}
		description, err := ValidateDescription(item.Description)
		if err != nil {
			return nil, fmt.Errorf("PR 账本损坏：%s：%w", id, err)
		}
		status, err := ParseStatus(string(item.Status))
		if err != nil {
			return nil, fmt.Errorf("PR 账本损坏：%s：%w", id, err)
		}
		note, err := ValidateNote(item.Note)
		if err != nil {
			return nil, fmt.Errorf("PR 账本损坏：%s：%w", id, err)
		}
		if item.CreatedAt.IsZero() {
			return nil, fmt.Errorf("PR 账本损坏：%s：缺少创建时间", id)
		}
		if item.UpdatedAt.IsZero() {
			return nil, fmt.Errorf("PR 账本损坏：%s：缺少更新时间", id)
		}
		if status == StatusOpen {
			if other, ok := openBranches[item.Branch]; ok {
				return nil, fmt.Errorf("PR 账本损坏：分支 %s 同时有两条 open 的 PR：%s 与 %s", item.Branch, other, id)
			}
			openBranches[item.Branch] = id
		}
		item.ID = id
		item.Title = title
		item.Description = description
		item.Status = status
		item.Note = note
		ids[id] = true
		b.items = append(b.items, clonePR(item))
	}
	return b, nil
}

// State 返回 PR 账本的深拷贝持久化形态。
func (b *Board) State() BoardState {
	items := make([]PR, len(b.items))
	for i, item := range b.items {
		items[i] = clonePR(item)
	}
	return BoardState{NextSeq: b.nextSeq, Items: items}
}

// Create 为分支创建一条 open 的 PR；同一分支已有 open 的 PR 时拒绝。
func (b *Board) Create(branchName branch.Name, commit, title, description string, now time.Time) (PR, error) {
	if err := branch.ValidateCommit(commit); err != nil {
		return PR{}, err
	}
	title, err := ValidateTitle(title)
	if err != nil {
		return PR{}, err
	}
	description, err = ValidateDescription(description)
	if err != nil {
		return PR{}, err
	}
	key := branchName.String()
	for _, item := range b.items {
		if item.Branch == key && item.Status == StatusOpen {
			return PR{}, fmt.Errorf("分支 %s 已有待处理的 PR %s，请使用 pr update 更新", key, item.ID)
		}
	}
	item := PR{
		ID:          FormatID(b.nextSeq),
		Branch:      key,
		Commit:      commit,
		Title:       title,
		Description: description,
		Status:      StatusOpen,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	b.nextSeq++
	b.items = append(b.items, item)
	return clonePR(item), nil
}

// Find 按 PR 编号或分支名定位一条 PR。
// 分支名优先命中该分支当前 open 的 PR，其次命中编号最大的一条。
func (b *Board) Find(selector string) (PR, error) {
	idx, err := b.findIndex(selector)
	if err != nil {
		return PR{}, err
	}
	return clonePR(b.items[idx]), nil
}

func (b *Board) findIndex(selector string) (int, error) {
	id, _, idErr := ParseID(selector)
	if idErr == nil {
		for i := range b.items {
			if b.items[i].ID == id {
				return i, nil
			}
		}
		return -1, fmt.Errorf("未找到 PR %s", id)
	}
	name, nameErr := branch.ParseName(selector)
	if nameErr != nil {
		return -1, fmt.Errorf("无法定位 PR %q：既不是 PR 编号，也不是分支名：%w", selector, errors.Join(idErr, nameErr))
	}
	key := name.String()
	best, bestSeq := -1, 0
	for i := range b.items {
		item := b.items[i]
		if item.Branch != key {
			continue
		}
		if item.Status == StatusOpen {
			return i, nil
		}
		_, seq, err := ParseID(item.ID)
		if err != nil {
			return -1, fmt.Errorf("PR 账本损坏：%w", err)
		}
		if seq > bestSeq {
			best, bestSeq = i, seq
		}
	}
	if best < 0 {
		return -1, fmt.Errorf("分支 %s 没有任何 PR", key)
	}
	return best, nil
}

// List 按条件筛选 PR，结果按编号倒序排列，最新的在前。
func (b *Board) List(f Filter) ([]PR, error) {
	status, err := ParseStatusFilter(f.Status)
	if err != nil {
		return nil, err
	}
	type numbered struct {
		item PR
		seq  int
	}
	matched := make([]numbered, 0, len(b.items))
	for _, item := range b.items {
		if status != "all" && item.Status != Status(status) {
			continue
		}
		if f.Branch != "" && item.Branch != f.Branch {
			continue
		}
		_, seq, err := ParseID(item.ID)
		if err != nil {
			return nil, fmt.Errorf("PR 账本损坏：%w", err)
		}
		matched = append(matched, numbered{item: clonePR(item), seq: seq})
	}
	sort.Slice(matched, func(i, j int) bool { return matched[i].seq > matched[j].seq })
	out := make([]PR, len(matched))
	for i, m := range matched {
		out[i] = m.item
	}
	return out, nil
}

// Update 修改一条 PR 的内容或状态，并维护状态流转规则。
func (b *Board) Update(selector string, in UpdateInput, now time.Time) (PR, error) {
	if in.Title == nil && in.Description == nil && in.Commit == nil && in.Status == nil && in.Note == nil {
		return PR{}, fmt.Errorf("未指定任何要更新的字段")
	}
	idx, err := b.findIndex(selector)
	if err != nil {
		return PR{}, err
	}
	item := b.items[idx]
	if item.Status == StatusMerged {
		return PR{}, fmt.Errorf("PR %s 已合并，不可再修改", item.ID)
	}
	values, err := validateUpdate(in)
	if err != nil {
		return PR{}, err
	}
	if err := b.checkStatusTransition(idx, item, in, values.target); err != nil {
		return PR{}, err
	}
	if err := checkContentEditable(item, in, values.target); err != nil {
		return PR{}, err
	}
	applyUpdate(&item, in, values, now)
	b.items[idx] = item
	return clonePR(item), nil
}

// updateValues 保存更新输入里字段校验通过后的值。
type updateValues struct {
	target      Status
	title       string
	description string
	note        string
}

// validateUpdate 校验更新输入里的字段取值。
func validateUpdate(in UpdateInput) (updateValues, error) {
	var out updateValues
	var err error
	if in.Status != nil {
		if out.target, err = ParseStatus(string(*in.Status)); err != nil {
			return updateValues{}, err
		}
	}
	if in.Title != nil {
		if out.title, err = ValidateTitle(*in.Title); err != nil {
			return updateValues{}, err
		}
	}
	if in.Description != nil {
		if out.description, err = ValidateDescription(*in.Description); err != nil {
			return updateValues{}, err
		}
	}
	if in.Commit != nil {
		if err := branch.ValidateCommit(*in.Commit); err != nil {
			return updateValues{}, err
		}
	}
	if in.Note != nil {
		if out.note, err = ValidateNote(*in.Note); err != nil {
			return updateValues{}, err
		}
	}
	return out, nil
}

// checkStatusTransition 校验状态变更是否符合状态机。
func (b *Board) checkStatusTransition(idx int, item PR, in UpdateInput, target Status) error {
	if in.Status == nil {
		return nil
	}
	if target == item.Status {
		return fmt.Errorf("PR %s 已是 %s 状态，无需重复变更", item.ID, item.Status)
	}
	switch target {
	case StatusMerged, StatusClosed:
		if item.Status != StatusOpen {
			return fmt.Errorf("PR %s 当前为 %s 状态，只有 open 的 PR 才能变更为 %s", item.ID, item.Status, target)
		}
	case StatusOpen:
		if item.Status != StatusClosed {
			return fmt.Errorf("PR %s 当前为 %s 状态，只有 closed 的 PR 才能重新打开", item.ID, item.Status)
		}
		for i := range b.items {
			if i != idx && b.items[i].Branch == item.Branch && b.items[i].Status == StatusOpen {
				return fmt.Errorf("分支 %s 已有待处理的 PR %s，不能重新打开 %s", item.Branch, b.items[i].ID, item.ID)
			}
		}
	}
	return nil
}

// checkContentEditable 校验标题、描述与提交只在 open 状态可改。
func checkContentEditable(item PR, in UpdateInput, target Status) error {
	if in.Title == nil && in.Description == nil && in.Commit == nil {
		return nil
	}
	result := item.Status
	if in.Status != nil {
		result = target
	}
	if result != StatusOpen {
		return fmt.Errorf("PR %s 不在 open 状态，不能修改标题、描述或提交", item.ID)
	}
	return nil
}

// applyUpdate 把校验通过的字段写入 PR。
func applyUpdate(item *PR, in UpdateInput, values updateValues, now time.Time) {
	if in.Title != nil {
		item.Title = values.title
	}
	if in.Description != nil {
		item.Description = values.description
	}
	if in.Commit != nil {
		item.Commit = *in.Commit
	}
	if in.Note != nil {
		item.Note = values.note
	}
	if in.Status != nil {
		item.Status = values.target
		if values.target == StatusOpen {
			item.ClosedAt = nil
		} else {
			closedAt := now
			item.ClosedAt = &closedAt
		}
	}
	item.UpdatedAt = now
}

func clonePR(item PR) PR {
	if item.ClosedAt != nil {
		closedAt := *item.ClosedAt
		item.ClosedAt = &closedAt
	}
	return item
}
