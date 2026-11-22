// Package app 实现体系反馈的用例编排：提交反馈（自动补充上下文）、筛选列表与更新处理状态。
package app

import (
	"strings"
	"sync"
	"time"

	feedback "eucli-code-factory/internal/feedback/domain"
)

// Store 是反馈记录的持久化端口，由基础设施层实现。
type Store interface {
	LoadFeedback() ([]feedback.Entry, error)
	SaveFeedback([]feedback.Entry) error
}

// ContextLocator 根据工作目录尽力解析所在的开发空间与分支，解析不到时返回空字符串。
type ContextLocator func(cwd string) (spaceID, spaceRoot, branch string)

// AddInput 是提交一条反馈的输入参数。
type AddInput struct {
	Kind   string
	Title  string
	Detail string
	Cwd    string
	Space  string
	Branch string
}

// Service 管理体系反馈记录。
type Service struct {
	mu      sync.Mutex
	store   Store
	version string
	locate  ContextLocator
	now     func() time.Time
}

// New 创建反馈用例服务。
func New(store Store, serverVersion string, locate ContextLocator, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{store: store, version: serverVersion, locate: locate, now: now}
}

// Add 校验并保存一条新反馈，自动补充时间戳、服务器版本与当前开发空间/分支上下文。
func (s *Service) Add(in AddInput) (feedback.Entry, error) {
	kind, err := feedback.ParseKind(in.Kind)
	if err != nil {
		return feedback.Entry{}, err
	}
	title, detail, err := feedback.ValidateContent(in.Title, in.Detail)
	if err != nil {
		return feedback.Entry{}, err
	}

	spaceID := strings.TrimSpace(in.Space)
	branch := strings.TrimSpace(in.Branch)
	var spaceRoot string
	if cwd := strings.TrimSpace(in.Cwd); cwd != "" && s.locate != nil {
		locSpace, locRoot, locBranch := s.locate(cwd)
		if spaceID == "" {
			spaceID = locSpace
			spaceRoot = locRoot
		} else if spaceID == locSpace {
			spaceRoot = locRoot
		}
		if branch == "" {
			branch = locBranch
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	entries, err := s.store.LoadFeedback()
	if err != nil {
		return feedback.Entry{}, err
	}
	entry := feedback.Entry{
		ID:            feedback.NextID(entries),
		CreatedAt:     s.now().UTC(),
		Kind:          kind,
		Title:         title,
		Detail:        detail,
		Status:        feedback.StatusOpen,
		SpaceID:       spaceID,
		SpaceRoot:     spaceRoot,
		Branch:        branch,
		ServerVersion: s.version,
	}
	entries = append(entries, entry)
	if err := s.store.SaveFeedback(entries); err != nil {
		return feedback.Entry{}, err
	}
	return entry, nil
}

// List 按状态与分类列出反馈。
func (s *Service) List(status, kind string) ([]feedback.Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entries, err := s.store.LoadFeedback()
	if err != nil {
		return nil, err
	}
	return feedback.Filter(entries, status, kind)
}

// UpdateStatus 更新指定反馈的状态与处理备注。
func (s *Service) UpdateStatus(id, rawStatus, note string) (feedback.Entry, error) {
	status, err := feedback.ParseStatus(rawStatus)
	if err != nil {
		return feedback.Entry{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	entries, err := s.store.LoadFeedback()
	if err != nil {
		return feedback.Entry{}, err
	}
	updated, item, err := feedback.UpdateStatus(entries, id, status, note, s.now())
	if err != nil {
		return feedback.Entry{}, err
	}
	if err := s.store.SaveFeedback(updated); err != nil {
		return feedback.Entry{}, err
	}
	return item, nil
}
