package app

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	gitview "eucli-repodesk/internal/gitview/domain"
)

const spaceID = "0123456789abcdef"

const (
	headMain = "1111111111111111111111111111111111111111"
	headX    = "2222222222222222222222222222222222222222"
)

type fakeTargets struct {
	list   []gitview.Target
	byRepo map[string][]gitview.Target
}

func (f *fakeTargets) Targets(_ context.Context, _, repoID string) ([]gitview.Target, error) {
	if repoID != "" && f.byRepo != nil {
		if list, ok := f.byRepo[repoID]; ok {
			return list, nil
		}
	}
	return f.list, nil
}

// fakeReader 记录调用；状态按工作树返回，可在测试中修改。
type fakeReader struct {
	mu          sync.Mutex
	status      map[string]gitview.WorktreeStatus
	statusCalls atomic.Int32
	commitCalls atomic.Int32
	logArgs     []string
	logWorktree string
	fileWT      string
	batchSize   int
}

func (r *fakeReader) Log(_ context.Context, wt string, tips []string, _, _ int) (gitview.LogPage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.logWorktree, r.logArgs = wt, tips
	return gitview.LogPage{}, nil
}

func (r *fakeReader) Commit(_ context.Context, _, commit string) (gitview.CommitDetail, error) {
	r.commitCalls.Add(1)
	return gitview.CommitDetail{ID: commit}, nil
}

func (r *fakeReader) Status(_ context.Context, wt string) (gitview.WorktreeStatus, error) {
	r.statusCalls.Add(1)
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.status[wt], nil
}

func (r *fakeReader) File(_ context.Context, wt string, _ gitview.FileQuery) (gitview.FilePair, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.fileWT = wt
	return gitview.FilePair{}, nil
}

func (r *fakeReader) setStatus(wt string, st gitview.WorktreeStatus) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.status[wt] = st
}

// fakeWatch 记录被监听的目录，测试通过 fire 模拟文件变化、fail 模拟监听中止。
type fakeWatch struct {
	mu       sync.Mutex
	onChange map[string]func()
	onFail   map[string]func(error)
	closed   map[string]int
}

func newFakeWatch() *fakeWatch {
	return &fakeWatch{onChange: map[string]func(){}, onFail: map[string]func(error){}, closed: map[string]int{}}
}

type closer func()

func (c closer) Close() error { c(); return nil }

func (f *fakeWatch) watch(dir string, onChange func(), onFail func(error)) (io.Closer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.onChange[dir], f.onFail[dir] = onChange, onFail
	return closer(func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.closed[dir]++
	}), nil
}

func (f *fakeWatch) fire(dir string) {
	f.mu.Lock()
	fn := f.onChange[dir]
	f.mu.Unlock()
	fn()
}

func (f *fakeWatch) fail(dir string) {
	f.mu.Lock()
	fn := f.onFail[dir]
	f.mu.Unlock()
	fn(errors.New("目录没了"))
}

func (f *fakeWatch) closedCount(dir string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.closed[dir]
}

type env struct {
	root    string
	targets *fakeTargets
	reader  *fakeReader
	watch   *fakeWatch
	svc     *Service
	errs    chan error
}

func newEnv(t *testing.T, idle time.Duration) *env {
	t.Helper()
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	gitDir := filepath.Join(repo, ".git")
	e := &env{root: root, reader: &fakeReader{status: map[string]gitview.WorktreeStatus{}}, watch: newFakeWatch(),
		errs: make(chan error, 16)}
	e.targets = &fakeTargets{list: []gitview.Target{
		{Name: "main", Main: true, CheckedOut: true, Worktree: repo, GitDir: gitDir, Head: headMain},
		{Name: "001-a/x", CheckedOut: true, Worktree: filepath.Join(root, "wt", "x"), GitDir: gitDir, Head: headX},
		{Name: "feat/ref-only", CheckedOut: false, GitDir: gitDir, Head: headX},
		{Name: "001-a/gone", CheckedOut: true, Worktree: filepath.Join(root, "wt", "gone"), GitDir: gitDir, Problem: "工作树不存在"},
	}}
	e.svc = New(Deps{Targets: e.targets, Reader: e.reader, Watch: e.watch.watch,
		Debounce: 10 * time.Millisecond, PollWait: 300 * time.Millisecond, Idle: idle,
		OnWatchError: func(err error) { e.errs <- err }})
	t.Cleanup(e.svc.Close)
	return e
}

func (e *env) wt(name string) string {
	for _, t := range e.targets.list {
		if t.Name == name {
			return t.Worktree
		}
	}
	panic(name)
}

func TestQueriesRouteToTheRightWorktree(t *testing.T) {
	e := newEnv(t, time.Minute)
	ctx := context.Background()
	if _, err := e.svc.Log(ctx, spaceID, "", "", 0, 0); err != nil {
		t.Fatal(err)
	}
	if e.reader.logWorktree != e.wt("main") || len(e.reader.logArgs) != 2 {
		t.Fatalf("全部目标的提交图应从主工作树读取、以两个 HEAD 为起点：%s %v", e.reader.logWorktree, e.reader.logArgs)
	}
	if _, err := e.svc.Log(ctx, spaceID, "", "001-a/x", 0, 0); err != nil || e.reader.logArgs[0] != headX {
		t.Fatalf("指定目标的起点应是它的 HEAD：%v %v", e.reader.logArgs, err)
	}
	if _, err := e.svc.Log(ctx, spaceID, "", "feat/ref-only", 0, 0); err != nil || e.reader.logArgs[0] != headX {
		t.Fatalf("未检出本地分支应可查看提交图：%v %v", e.reader.logArgs, err)
	}
	if _, err := e.svc.Status(ctx, spaceID, "", "feat/ref-only"); err == nil || !strings.Contains(err.Error(), "未检出到工作树") {
		t.Fatalf("未检出本地分支查询未提交改动应明确提示：%v", err)
	}
	if _, err := e.svc.Log(ctx, spaceID, "", "001-a/gone", 0, 0); err == nil {
		t.Fatal("不可查看的目标应报错")
	}
	if _, err := e.svc.Status(ctx, spaceID, "", "001-a/gone"); err == nil || !strings.Contains(err.Error(), "工作树不存在") {
		t.Fatalf("不可查看的目标应带原因报错：%v", err)
	}
	if _, err := e.svc.File(ctx, spaceID, "", gitview.FileQuery{Scope: gitview.FileScope{Side: gitview.SideUnstaged, Target: "001-a/x"}, Path: "a.go"}); err != nil ||
		e.reader.fileWT != e.wt("001-a/x") {
		t.Fatalf("未暂存文件应从目标工作树读取：%s %v", e.reader.fileWT, err)
	}
	if _, err := e.svc.File(ctx, spaceID, "", gitview.FileQuery{Scope: gitview.FileScope{Side: gitview.SideCommit, Commit: headX}, Path: "a.go"}); err != nil ||
		e.reader.fileWT != e.wt("main") {
		t.Fatalf("提交中的文件应从主工作树读取：%s %v", e.reader.fileWT, err)
	}
	if _, err := e.svc.File(ctx, spaceID, "", gitview.FileQuery{Scope: gitview.FileScope{Side: gitview.SideStaged}, Path: "a.go"}); err == nil {
		t.Fatal("缺少 target 的暂存区查询应被拒绝")
	}

	// 多子仓库路由与监听键隔离。
	docsRepo := filepath.Join(e.root, "docs")
	docsGitDir := filepath.Join(docsRepo, ".git")
	e.targets.byRepo = map[string][]gitview.Target{
		"docs": {{Name: "main", Main: true, CheckedOut: true, Worktree: docsRepo, GitDir: docsGitDir, Head: headX}},
	}
	if _, err := e.svc.Log(ctx, spaceID, "docs", "main", 0, 0); err != nil || e.reader.logWorktree != docsRepo {
		t.Fatalf("指定子仓库应路由到对应主工作树：%s %v", e.reader.logWorktree, err)
	}
	if _, err := e.svc.Changes(ctx, spaceID, "docs", "main", 0); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.watch.onChange[docsGitDir]; !ok {
		t.Fatal("子仓库监听应隔离挂载到对应 .git 目录")
	}
}

func TestCommitIsCached(t *testing.T) {
	e := newEnv(t, time.Minute)
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		if d, err := e.svc.Commit(ctx, spaceID, "", headX); err != nil || d.ID != headX {
			t.Fatal(d, err)
		}
	}
	if n := e.reader.commitCalls.Load(); n != 1 {
		t.Fatalf("同一提交只应读取一次，实际 %d 次", n)
	}
	if _, err := e.svc.Commit(ctx, spaceID, "", "HEAD"); err == nil {
		t.Fatal("不完整的提交号应被拒绝")
	}
}

func TestCommitCacheEvictsOldest(t *testing.T) {
	c := newCommitCache(2)
	c.put("a", gitview.CommitDetail{ID: "a"})
	c.put("b", gitview.CommitDetail{ID: "b"})
	c.put("c", gitview.CommitDetail{ID: "c"})
	if _, ok := c.get("a"); ok {
		t.Fatal("最早的条目应被淘汰")
	}
	if _, ok := c.get("c"); !ok {
		t.Fatal("新条目应在缓存中")
	}
}

func TestChangesWakesOnlyOnRealChange(t *testing.T) {
	e := newEnv(t, time.Minute)
	ctx := context.Background()
	wt := e.wt("001-a/x")
	v0, err := e.svc.Changes(ctx, spaceID, "", "001-a/x", 0)
	if err != nil || v0 == 0 {
		t.Fatalf("首次调用应开始监听并返回版本号：%d %v", v0, err)
	}
	gitDir := filepath.Join(e.root, "repo", ".git")
	if _, ok := e.watch.onChange[gitDir]; !ok {
		t.Fatal("仓库元数据目录应被监听")
	}
	// 工作树不监听：里面的文件改动不会触发重算，改由界面按需查询。
	if _, ok := e.watch.onChange[wt]; ok {
		t.Fatal("工作树不应被监听：大仓库上会把磁盘拖满")
	}

	// 有变化信号但状态没变：等到超时，版本号不变。
	start := time.Now()
	go func() { time.Sleep(30 * time.Millisecond); e.watch.fire(gitDir) }()
	if v, err := e.svc.Changes(ctx, spaceID, "", "001-a/x", v0); err != nil || v != v0 {
		t.Fatalf("状态未变时版本号不应推进：%d %v", v, err)
	}
	if time.Since(start) < 250*time.Millisecond {
		t.Fatal("状态未变时应等到超时")
	}

	// 状态真的变了：等待者被唤醒，版本号推进。
	go func() {
		time.Sleep(30 * time.Millisecond)
		e.reader.setStatus(wt, gitview.WorktreeStatus{Head: headX, Unstaged: []gitview.FileChange{{Path: "a.go", Kind: gitview.Modified}}})
		e.watch.fire(gitDir)
	}()
	start = time.Now()
	v1, err := e.svc.Changes(ctx, spaceID, "", "001-a/x", v0)
	if err != nil || v1 <= v0 {
		t.Fatalf("状态变化后版本号应推进：%d → %d %v", v0, v1, err)
	}
	if time.Since(start) >= 250*time.Millisecond {
		t.Fatal("状态变化后应立即唤醒，而不是等到超时")
	}
	// since 落后时立即返回当前版本号。
	if v, err := e.svc.Changes(ctx, spaceID, "", "001-a/x", v0); err != nil || v != v1 {
		t.Fatalf("since 落后时应立即返回当前版本：%d %v", v, err)
	}
}

func TestChangesDebouncesBursts(t *testing.T) {
	e := newEnv(t, time.Minute)
	ctx := context.Background()
	if _, err := e.svc.Changes(ctx, spaceID, "", "001-a/x", 0); err != nil {
		t.Fatal(err)
	}
	gitDir := filepath.Join(e.root, "repo", ".git")
	before := e.reader.statusCalls.Load()
	for i := 0; i < 50; i++ {
		e.watch.fire(gitDir)
	}
	time.Sleep(100 * time.Millisecond)
	if n := e.reader.statusCalls.Load() - before; n < 1 || n > 2 {
		t.Fatalf("一阵密集的变化应合并为一两次重算，实际 %d 次", n)
	}
}

func TestIdleTargetsStopWatching(t *testing.T) {
	e := newEnv(t, 60*time.Millisecond)
	ctx := context.Background()
	gitDir := filepath.Join(e.root, "repo", ".git")
	if _, err := e.svc.Changes(ctx, spaceID, "", "001-a/x", 0); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for e.watch.closedCount(gitDir) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("没人轮询的目标应停止监听")
		}
		time.Sleep(10 * time.Millisecond)
	}
	// 再次轮询会重新开始监听，版本号继续递增而不是回到旧值。
	v, err := e.svc.Changes(ctx, spaceID, "", "001-a/x", 0)
	if err != nil || v < 2 {
		t.Fatalf("重新监听后版本号应继续递增：%d %v", v, err)
	}
}

func TestWatchFailureWakesWaitersAndRetires(t *testing.T) {
	e := newEnv(t, time.Minute)
	ctx := context.Background()
	gitDir := filepath.Join(e.root, "repo", ".git")
	v0, err := e.svc.Changes(ctx, spaceID, "", "001-a/x", 0)
	if err != nil {
		t.Fatal(err)
	}
	go func() { time.Sleep(30 * time.Millisecond); e.watch.fail(gitDir) }()
	start := time.Now()
	if v, err := e.svc.Changes(ctx, spaceID, "", "001-a/x", v0); err != nil || v == v0 {
		t.Fatalf("监听中止时等待者应被唤醒并看到新版本：%d %v", v, err)
	}
	if time.Since(start) >= 250*time.Millisecond {
		t.Fatal("监听中止时应立即唤醒")
	}
	select {
	case err := <-e.errs:
		if err == nil {
			t.Fatal("监听中止应报告错误")
		}
	case <-time.After(time.Second):
		t.Fatal("监听中止应报告错误")
	}
	deadline := time.Now().Add(2 * time.Second)
	for e.watch.closedCount(gitDir) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("中止的监听应被关闭")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestChangesCancelledByContext(t *testing.T) {
	e := newEnv(t, time.Minute)
	v0, err := e.svc.Changes(context.Background(), spaceID, "", "001-a/x", 0)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := e.svc.Changes(ctx, spaceID, "", "001-a/x", v0); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("请求取消时应返回取消错误：%v", err)
	}
}

func TestWatchDirs(t *testing.T) {
	repo := filepath.Join("E:", "space", "repo")
	gitDir := filepath.Join(repo, ".git")
	// 主工作树与分支工作树都只监听仓库元数据目录：工作树本身不监听。
	for _, target := range []gitview.Target{
		{Worktree: repo, GitDir: gitDir},
		{Worktree: filepath.Join("E:", "space", "wt", "x"), GitDir: gitDir},
	} {
		got := watchDirs(target)
		if len(got) != 1 || got[0] != gitDir {
			t.Fatalf("应只监听仓库元数据目录，实际：%v", got)
		}
		if target.Worktree == gitDir {
			t.Fatalf("工作树不该出现在监听列表里：%v", got)
		}
	}
}

// Files 记录批量取内容时用的工作树与文件数。
func (r *fakeReader) Files(_ context.Context, wt string, q gitview.FilesQuery) ([]gitview.FileContent, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.fileWT = wt
	r.batchSize = len(q.Items)
	out := make([]gitview.FileContent, 0, len(q.Items))
	for _, item := range q.Items {
		out = append(out, gitview.FileContent{Path: item.Path})
	}
	return out, nil
}
