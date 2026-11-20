package app

import (
	"context"
	"fmt"
	"sort"
	"strings"

	adapter "eucli-code-factory/internal/adapter/domain"
	branch "eucli-code-factory/internal/branch/domain"
	instanceapp "eucli-code-factory/internal/instance/app"
	instance "eucli-code-factory/internal/instance/domain"
	mergequeue "eucli-code-factory/internal/mergequeue/domain"
	seedapp "eucli-code-factory/internal/seed/app"
	spaceapp "eucli-code-factory/internal/space/app"
	space "eucli-code-factory/internal/space/domain"
)

// RoundResult 是执行一轮的结果。
type RoundResult struct {
	Idle  bool          `json:"idle"`            // 队列为空，没有可处理的分支，未执行也未记录
	Round *RoundSummary `json:"round,omitempty"` // 本轮摘要；Idle 时为空
	Seed  *SeedUpdate   `json:"seed,omitempty"`  // main 前进后的种子更新；main 没有前进时为空
}

// SeedUpdate 是一轮中 main 前进后的种子更新：成功时为更新结果，失败时为原因。失败不影响本轮结果（D23）。
type SeedUpdate struct {
	Result  *seedapp.UpdateResult `json:"result,omitempty"`
	Failure string                `json:"failure,omitempty"`
}

// RunRound 对开发空间执行一轮合并：核对 main（D7），检查排队分支（D3），在 integration 上叠加（D1、D2），
// 集成测试并定位问题分支（D4、D5），main 快进到测过的提交（D6、D17），进入 main 的分支退役（D8），写入轮次记录（D9、D10），
// main 前进时紧接着更新种子（D23）。只在读写合并队列时持有开发空间的串行化。写入记录前出错时整轮失败，main 与队列都不变。
func (s *Service) RunRound(ctx context.Context, id space.ID) (RoundResult, error) {
	sp, err := s.d.Spaces.Open(id)
	if err != nil {
		return RoundResult{}, err
	}
	start := s.d.Now()
	var q *mergequeue.Queue
	err = s.d.Spaces.Serialize(id, func() error {
		q, err = s.d.Queues.LoadQueue(sp.Layout.Root())
		return err
	})
	if err != nil {
		return RoundResult{}, err
	}
	items := q.Items()
	if len(items) == 0 {
		return RoundResult{Idle: true}, nil
	}

	r := newRound(s.d, id, sp, q)
	if err := r.checkStart(ctx); err != nil {
		return RoundResult{}, fmt.Errorf("第 %d 轮无法开始：%w", r.number, err)
	}
	cands, err := r.screen(ctx, items)
	if err != nil {
		return RoundResult{}, err
	}
	if cands, err = r.stackBatch(ctx, cands); err != nil {
		return RoundResult{}, err
	}
	accepted, err := r.locate(ctx, cands)
	if err != nil {
		return RoundResult{}, err
	}
	mainAfter, err := r.advance(ctx, accepted)
	if err != nil {
		return RoundResult{}, err
	}
	rec := mergequeue.Round{Number: r.number, Start: start, MainBefore: r.main, MainAfter: mainAfter,
		Merged: accepted, Rejected: r.sortedRejections(), RetireFailures: r.retire(ctx, accepted)}
	rec.End = s.d.Now()
	if err := s.record(id, sp, rec); err != nil {
		if mainAfter != r.main {
			return RoundResult{}, fmt.Errorf("main 已快进到 %s，但写入第 %d 轮记录失败，合并队列记录的 main 与实际不一致，需要人工处理：%w",
				mainAfter, r.number, err)
		}
		return RoundResult{}, err
	}
	summary := summarizeRound(rec)
	res := RoundResult{Round: &summary}
	if mainAfter != r.main {
		res.Seed = s.updateSeeds(ctx, id)
	}
	return res, nil
}

// updateSeeds 在 main 前进后更新种子。它在本轮作业内进行，与下一轮及手动的种子更新互斥；失败只记入结果。
func (s *Service) updateSeeds(ctx context.Context, id space.ID) *SeedUpdate {
	res, err := s.d.Seeds.Update(ctx, id)
	if err != nil {
		return &SeedUpdate{Failure: err.Error()}
	}
	return &SeedUpdate{Result: &res}
}

// record 在串行化内重新读取合并队列，写入本轮记录并保存。
func (s *Service) record(id space.ID, sp spaceapp.Space, rec mergequeue.Round) error {
	root := sp.Layout.Root()
	return s.d.Spaces.Serialize(id, func() error {
		q, err := s.d.Queues.LoadQueue(root)
		if err != nil {
			return err
		}
		if err := q.RecordRound(rec); err != nil {
			return err
		}
		return s.d.Queues.SaveQueue(root, q)
	})
}

// round 是进行中的一轮。
type round struct {
	d           Deps
	id          space.ID
	sp          spaceapp.Space
	recorded    *mergequeue.Queue // 本轮开始时读取的合并队列，用于核对 main
	number      int
	main        string // 本轮开始时 main 的提交号
	integration string // integration 工作树
	queued      map[string]string
	order       map[string]int
	rejected    []mergequeue.BranchReason
	failures    map[string]string // 集合键 → 该集合不通过的原因
	passed      map[string]string // 集合键 → 该集合通过时 integration 的提交号（D17）
}

func newRound(d Deps, id space.ID, sp spaceapp.Space, q *mergequeue.Queue) *round {
	r := &round{d: d, id: id, sp: sp, recorded: q, number: q.NextRound(), main: q.Main(),
		integration: sp.Layout.Worktree(space.IntegrationCell()),
		queued:      map[string]string{}, order: map[string]int{}, failures: map[string]string{}, passed: map[string]string{}}
	for i, it := range q.Items() {
		r.queued[it.Branch.String()] = it.Commit
		r.order[it.Branch.String()] = i
	}
	return r
}

func (r *round) reject(name branch.Name, reason string) {
	r.rejected = append(r.rejected, mergequeue.BranchReason{Branch: name, Reason: reason})
}

// sortedRejections 返回本轮退回的分支，按排队先后排列。
func (r *round) sortedRejections() []mergequeue.BranchReason {
	out := append([]mergequeue.BranchReason(nil), r.rejected...)
	sort.SliceStable(out, func(i, j int) bool { return r.order[out[i].Branch.String()] < r.order[out[j].Branch.String()] })
	return out
}

// checkStart 检查源码仓库在 main 上、integration 工作树在 integration 分支上，并核对 main 的位置。
func (r *round) checkStart(ctx context.Context) error {
	if err := r.checkOnBranch(ctx, r.sp.Layout.SourceRepo(), r.sp.Config.MainBranch); err != nil {
		return err
	}
	if err := r.checkOnBranch(ctx, r.integration, space.IntegrationBranch); err != nil {
		return err
	}
	return r.checkMain(ctx)
}

func (r *round) checkOnBranch(ctx context.Context, dir, want string) error {
	current, err := r.d.Git.CurrentBranch(ctx, dir)
	if err != nil {
		return err
	}
	if current != want {
		return fmt.Errorf("%s 应在分支 %s 上，实际在 %s；请切回 %s", dir, want, current, want)
	}
	return nil
}

// checkMain 核对 main 的实际位置与合并队列的记录一致（D7）。
func (r *round) checkMain(ctx context.Context) error {
	actual, err := r.d.Git.ResolveCommit(ctx, r.sp.Layout.SourceRepo(), "refs/heads/"+r.sp.Config.MainBranch)
	if err != nil {
		return err
	}
	return r.recorded.CheckMain(actual)
}

// screen 检查排队分支仍存在、末端仍是排队时的提交（D3），返回可以参加本轮的分支。
func (r *round) screen(ctx context.Context, items []mergequeue.Item) ([]branch.Name, error) {
	repo := r.sp.Layout.SourceRepo()
	var cands []branch.Name
	for _, it := range items {
		exists, err := r.d.Git.BranchExists(ctx, repo, it.Branch.String())
		if err != nil {
			return nil, err
		}
		if !exists {
			r.reject(it.Branch, "分支已不存在")
			continue
		}
		tip, err := r.d.Git.ResolveCommit(ctx, repo, "refs/heads/"+it.Branch.String())
		if err != nil {
			return nil, err
		}
		if tip != it.Commit {
			r.reject(it.Branch, fmt.Sprintf("排队后又有新提交（排队时 %s，现在 %s），需重新自测后排队", it.Commit, tip))
			continue
		}
		cands = append(cands, it.Branch)
	}
	return cands, nil
}

// resetIntegration 把 integration 工作树重置到 commit，并清除未跟踪的文件。
func (r *round) resetIntegration(ctx context.Context, commit string) error {
	if err := r.d.Git.ResetHard(ctx, r.integration, commit); err != nil {
		return err
	}
	return r.d.Git.Clean(ctx, r.integration)
}

// merge 在 integration 上叠加分支排队时的提交（D1）。
func (r *round) merge(ctx context.Context, name branch.Name) (string, []string, error) {
	return r.d.Git.Merge(ctx, r.integration, r.queued[name.String()],
		fmt.Sprintf("eucli-cfd 第 %d 轮：合并 %s", r.number, name))
}

// stackBatch 从 main 起依次叠加全部候选分支：冲突的分支退回（D2），没有带来任何改动的分支退回；返回其余分支。
func (r *round) stackBatch(ctx context.Context, cands []branch.Name) ([]branch.Name, error) {
	if err := r.resetIntegration(ctx, r.main); err != nil {
		return nil, err
	}
	head := r.main
	var kept []branch.Name
	for _, n := range cands {
		next, conflicts, err := r.merge(ctx, n)
		if err != nil {
			return nil, err
		}
		switch {
		case len(conflicts) > 0:
			r.reject(n, fmt.Sprintf("叠加时发生冲突，冲突文件：%s；请变基到最新 main、重新自测后再排队", strings.Join(conflicts, "、")))
		case next == head:
			r.reject(n, "叠加后没有任何改动：排队的提交已包含在 main 或本轮先叠加的分支中；不再需要该分支时请手动退役")
		default:
			kept = append(kept, n)
			head = next
		}
	}
	return kept, nil
}

// locate 用定位器驱动集成测试（D5），退回定位出的问题分支，返回可进入 main 的分支。
func (r *round) locate(ctx context.Context, cands []branch.Name) ([]branch.Name, error) {
	loc := mergequeue.NewLocator(cands)
	for {
		set, done := loc.Next()
		if done {
			break
		}
		passed, err := r.test(ctx, set)
		if err != nil {
			return nil, err
		}
		if err := loc.Report(passed); err != nil {
			return nil, err
		}
	}
	out, err := loc.Outcome()
	if err != nil {
		return nil, err
	}
	for _, l := range out.Rejected {
		reason, err := r.locatedReason(l, out.Accepted)
		if err != nil {
			return nil, err
		}
		r.reject(l.Branch, reason)
	}
	return out.Accepted, nil
}

// test 在 main 上依次叠加 set 并做集成测试，记下不通过的原因或通过时的提交号。
// 叠加冲突、清单不合法、测试失败都视为不通过；本轮被中断时报错，不当作不通过。
func (r *round) test(ctx context.Context, set []branch.Name) (bool, error) {
	head, failure, err := r.stack(ctx, set)
	if err != nil {
		return false, err
	}
	if failure == "" {
		failure = r.integrationTest(ctx)
	}
	if err := ctx.Err(); err != nil {
		return false, fmt.Errorf("第 %d 轮被中断：%w", r.number, err)
	}
	key := setKey(set)
	if failure != "" {
		r.failures[key] = failure
		return false, nil
	}
	r.passed[key] = head
	return true, nil
}

// stack 从 main 起依次叠加 set，返回叠加后的提交号；发生冲突时返回不通过的原因。
func (r *round) stack(ctx context.Context, set []branch.Name) (head, failure string, err error) {
	if err := r.resetIntegration(ctx, r.main); err != nil {
		return "", "", err
	}
	head = r.main
	for _, n := range set {
		next, conflicts, err := r.merge(ctx, n)
		if err != nil {
			return "", "", err
		}
		if len(conflicts) > 0 {
			return "", fmt.Sprintf("叠加 %s 时发生冲突，冲突文件：%s", n, strings.Join(conflicts, "、")), nil
		}
		head = next
	}
	return head, "", nil
}

// integrationTest 在 integration 工作树上执行实例测试（D4），返回不通过的原因；通过时为空。
func (r *round) integrationTest(ctx context.Context) string {
	m, err := r.d.Manifests.LoadManifest(r.integration)
	if err != nil {
		return err.Error()
	}
	c, err := integrationContext(r.sp, m)
	if err != nil {
		return err.Error()
	}
	if err := r.d.Tester.Run(ctx, m, c); err != nil {
		return fmt.Sprintf("%v（日志：%s）", err, instanceapp.LogDir(c))
	}
	return ""
}

// integrationContext 组装 integration 的注入信息：integration 工作树与运行区、固定槽位与身份后缀、共享依赖仓库。
func integrationContext(sp spaceapp.Space, m adapter.Manifest) (adapter.Context, error) {
	return instance.AdapterContext(sp.Layout, space.IntegrationCell(), branch.IntegrationSlot, instance.IntegrationSuffix,
		sp.Config.Ports, m.Ports)
}

// locatedReason 返回定位出的问题分支的退回原因，附上判定它时所测集合的失败原因。
// 单独测试失败：判定集合是它自己。组合失败：逐个叠加时，判定集合是排在它之前、已确认可进入的分支再加上它。
func (r *round) locatedReason(l mergequeue.Located, accepted []branch.Name) (string, error) {
	var prior []branch.Name
	if l.Cause == mergequeue.CauseCombination {
		for _, a := range accepted {
			if r.order[a.String()] < r.order[l.Branch.String()] {
				prior = append(prior, a)
			}
		}
	}
	set := append(append([]branch.Name(nil), prior...), l.Branch)
	failure, ok := r.failures[setKey(set)]
	if !ok {
		return "", fmt.Errorf("第 %d 轮：找不到分支 %s 被判定有问题时所测集合（%s）的失败原因",
			r.number, l.Branch, strings.Join(names(set), "、"))
	}
	reason := l.Cause.Describe()
	if len(prior) > 0 {
		reason += fmt.Sprintf("（逐个叠加时，在 %s 之后加入）", strings.Join(names(prior), "、"))
	}
	return reason + "：" + failure, nil
}

// advance 让 main 快进到可进入集合测试通过时的 integration 提交（D6、D17），返回本轮结束时 main 的提交号。
// integration 先重置到 main 将要到达的提交：失败时 main 尚未改动，整轮可以重来。
func (r *round) advance(ctx context.Context, accepted []branch.Name) (string, error) {
	if len(accepted) == 0 {
		return r.main, r.resetIntegration(ctx, r.main)
	}
	target, ok := r.passed[setKey(accepted)]
	if !ok {
		return "", fmt.Errorf("第 %d 轮：找不到可进入 main 的集合（%s）测试通过时的提交",
			r.number, strings.Join(names(accepted), "、"))
	}
	if err := r.resetIntegration(ctx, target); err != nil {
		return "", err
	}
	if err := r.checkMain(ctx); err != nil {
		return "", fmt.Errorf("第 %d 轮无法让 main 前进：%w", r.number, err)
	}
	if err := r.d.Git.FastForward(ctx, r.sp.Layout.SourceRepo(), target); err != nil {
		return "", fmt.Errorf("第 %d 轮无法让 main 快进到 %s：%w", r.number, target, err)
	}
	return target, nil
}

// retire 退役进入 main 的分支（D8），返回退役失败的分支及原因；退役失败不影响 main。
func (r *round) retire(ctx context.Context, merged []branch.Name) []mergequeue.BranchReason {
	var failures []mergequeue.BranchReason
	for _, n := range merged {
		if err := r.d.Branches.RetireMerged(ctx, r.id, n.String()); err != nil {
			failures = append(failures, mergequeue.BranchReason{Branch: n, Reason: err.Error()})
		}
	}
	return failures
}

// setKey 是分支集合的键：分支名不含换行，按顺序拼接即可。
func setKey(set []branch.Name) string { return strings.Join(names(set), "\n") }
