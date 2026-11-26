// Package app 实现 PR 的用例：创建、列出、查看与更新，并在返回时实时补充分支动态信息。
package app

import (
	"context"
	"fmt"
	"time"

	branch "eucli-code-factory/internal/branch/domain"
	pr "eucli-code-factory/internal/pr/domain"
	spaceapp "eucli-code-factory/internal/space/app"
	space "eucli-code-factory/internal/space/domain"
)

// Spaces 打开开发空间，并串行化同一开发空间上修改 PR 账本的操作。
type Spaces interface {
	Open(id space.ID) (spaceapp.Space, error)
	Serialize(id space.ID, fn func() error) error
}

// Store 读写开发空间内的 PR 账本。
type Store interface {
	LoadPRs(spaceRoot string) (*pr.Board, error)
	SavePRs(spaceRoot string, board *pr.Board) error
}

// Branches 提供分支侧的检查：自测准入门槛与分支实时快照。
type Branches interface {
	CheckSubmittable(ctx context.Context, id space.ID, rawBranch string) (commit string, err error)
	Snapshot(ctx context.Context, id space.ID, rawBranch string) (BranchSnapshot, error)
}

// VerifySummary 是分支最近一次自测的结果摘要。
type VerifySummary struct {
	Commit string
	Result string
	Reason string
	Time   time.Time
}

// BranchSnapshot 是分支的实时状态：是否仍在登记表中、工作树路径、当前 HEAD 与最近一次自测。
type BranchSnapshot struct {
	Exists      bool
	Worktree    string
	CurrentHead string
	LastVerify  *VerifySummary
}

// Deps 汇集 PR 用例依赖的外部能力。
type Deps struct {
	Spaces   Spaces
	Store    Store
	Branches Branches
	Now      func() time.Time
}

// Service 实现 PR 用例。
type Service struct {
	d Deps
}

// New 创建 PR 服务。
func New(d Deps) *Service {
	if d.Now == nil {
		d.Now = time.Now
	}
	return &Service{d: d}
}

// CreateInput 是创建 PR 的输入参数。
type CreateInput struct {
	Branch      string
	Title       string
	Description string
}

// UpdateInput 是更新 PR 的输入参数：字段为 nil 表示不修改，Sync 为真时校验当前 HEAD 已自测通过并刷新提交号。
type UpdateInput struct {
	Title       *string
	Description *string
	Note        *string
	Status      *pr.Status
	Sync        bool
}

// View 是一条 PR 及其分支的动态信息。
type View struct {
	PR            pr.PR
	BranchExists  bool
	Worktree      string
	CurrentHead   string
	HeadMatchesPR bool
	LastVerify    *VerifySummary
}

// Create 为已通过自测的分支创建 PR：校验输入与自测门槛后写入账本，不触发任何合并。
func (s *Service) Create(ctx context.Context, id space.ID, in CreateInput) (View, error) {
	name, err := branch.ParseName(in.Branch)
	if err != nil {
		return View{}, err
	}
	title, err := pr.ValidateTitle(in.Title)
	if err != nil {
		return View{}, err
	}
	description, err := pr.ValidateDescription(in.Description)
	if err != nil {
		return View{}, err
	}
	sp, err := s.d.Spaces.Open(id)
	if err != nil {
		return View{}, err
	}
	commit, err := s.d.Branches.CheckSubmittable(ctx, id, name.String())
	if err != nil {
		return View{}, err
	}
	var created pr.PR
	err = s.d.Spaces.Serialize(id, func() error {
		board, err := s.d.Store.LoadPRs(sp.Layout.Root())
		if err != nil {
			return err
		}
		if created, err = board.Create(name, commit, title, description, s.d.Now()); err != nil {
			return err
		}
		return s.d.Store.SavePRs(sp.Layout.Root(), board)
	})
	if err != nil {
		return View{}, err
	}
	return s.view(ctx, id, created)
}

// List 按条件列出 PR，按编号倒序；同一分支只查询一次动态信息。
func (s *Service) List(ctx context.Context, id space.ID, f pr.Filter) ([]View, error) {
	sp, err := s.d.Spaces.Open(id)
	if err != nil {
		return nil, err
	}
	board, err := s.d.Store.LoadPRs(sp.Layout.Root())
	if err != nil {
		return nil, err
	}
	items, err := board.List(f)
	if err != nil {
		return nil, err
	}
	snaps := map[string]BranchSnapshot{}
	views := make([]View, 0, len(items))
	for _, item := range items {
		snap, ok := snaps[item.Branch]
		if !ok {
			if snap, err = s.d.Branches.Snapshot(ctx, id, item.Branch); err != nil {
				return nil, err
			}
			snaps[item.Branch] = snap
		}
		views = append(views, buildView(item, snap))
	}
	return views, nil
}

// Get 按 PR 编号或分支名定位一条 PR。
func (s *Service) Get(ctx context.Context, id space.ID, selector string) (View, error) {
	sp, err := s.d.Spaces.Open(id)
	if err != nil {
		return View{}, err
	}
	board, err := s.d.Store.LoadPRs(sp.Layout.Root())
	if err != nil {
		return View{}, err
	}
	item, err := board.Find(selector)
	if err != nil {
		return View{}, err
	}
	return s.view(ctx, id, item)
}

// Update 更新 PR 的内容或状态；Sync 为真时先校验分支当前 HEAD 已自测通过并刷新提交号。
func (s *Service) Update(ctx context.Context, id space.ID, selector string, in UpdateInput) (View, error) {
	sp, err := s.d.Spaces.Open(id)
	if err != nil {
		return View{}, err
	}
	update := pr.UpdateInput{Title: in.Title, Description: in.Description, Status: in.Status, Note: in.Note}
	target := selector
	if in.Sync {
		prID, commit, err := s.syncedCommit(ctx, id, sp, selector)
		if err != nil {
			return View{}, err
		}
		target = prID
		update.Commit = &commit
	}
	var updated pr.PR
	err = s.d.Spaces.Serialize(id, func() error {
		board, err := s.d.Store.LoadPRs(sp.Layout.Root())
		if err != nil {
			return err
		}
		if updated, err = board.Update(target, update, s.d.Now()); err != nil {
			return err
		}
		return s.d.Store.SavePRs(sp.Layout.Root(), board)
	})
	if err != nil {
		return View{}, err
	}
	return s.view(ctx, id, updated)
}

// syncedCommit 在进入串行化前取得同步所需的目标 PR 规范编号与提交号：只允许对 open 的 PR 同步，
// 且当前 HEAD 必须已自测通过。返回编号后，锁内直接按编号更新，不再按 selector 二次解析。
func (s *Service) syncedCommit(ctx context.Context, id space.ID, sp spaceapp.Space, selector string) (string, string, error) {
	board, err := s.d.Store.LoadPRs(sp.Layout.Root())
	if err != nil {
		return "", "", err
	}
	target, err := board.Find(selector)
	if err != nil {
		return "", "", err
	}
	if target.Status != pr.StatusOpen {
		return "", "", fmt.Errorf("PR %s 当前为 %s 状态，只有 open 的 PR 才能同步提交", target.ID, target.Status)
	}
	commit, err := s.d.Branches.CheckSubmittable(ctx, id, target.Branch)
	if err != nil {
		return "", "", err
	}
	return target.ID, commit, nil
}

// view 补充一条 PR 的动态信息。
func (s *Service) view(ctx context.Context, id space.ID, item pr.PR) (View, error) {
	snap, err := s.d.Branches.Snapshot(ctx, id, item.Branch)
	if err != nil {
		return View{}, err
	}
	return buildView(item, snap), nil
}

func buildView(item pr.PR, snap BranchSnapshot) View {
	return View{
		PR:            item,
		BranchExists:  snap.Exists,
		Worktree:      snap.Worktree,
		CurrentHead:   snap.CurrentHead,
		HeadMatchesPR: snap.Exists && snap.CurrentHead != "" && snap.CurrentHead == item.Commit,
		LastVerify:    snap.LastVerify,
	}
}
