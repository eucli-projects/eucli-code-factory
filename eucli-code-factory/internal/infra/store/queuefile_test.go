package store

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	branch "eucli-code-factory/internal/branch/domain"
	mergequeue "eucli-code-factory/internal/mergequeue/domain"
)

func TestQueueRoundTripAndStrictness(t *testing.T) {
	root := t.TempDir()
	files := SpaceFiles{}
	commit := func(c byte) string { return strings.Repeat(string(c), 40) }
	at := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)

	q, err := mergequeue.NewQueue(commit('0'))
	if err != nil {
		t.Fatal(err)
	}
	if err := files.SaveQueue(root, q); err != nil {
		t.Fatal(err)
	}
	if got, err := files.LoadQueue(root); err != nil || !reflect.DeepEqual(got.State(), q.State()) {
		t.Fatalf("初始队列读回不对：%v", err)
	}

	a, _ := branch.ParseName("012-sync-engine/storage")
	b, _ := branch.ParseName("012-sync-engine/api")
	for _, n := range []branch.Name{a, b} {
		if _, err := q.Enqueue(mergequeue.Item{Branch: n, Commit: commit('a'), Time: at}); err != nil {
			t.Fatal(err)
		}
	}
	if err := q.RecordRound(mergequeue.Round{
		Number: 1, Start: at, End: at.Add(3 * time.Minute), MainBefore: commit('0'), MainAfter: commit('1'),
		Merged:         []branch.Name{a},
		Rejected:       []mergequeue.BranchReason{{Branch: b, Reason: "叠加冲突", Conflict: true}},
		RetireFailures: []mergequeue.BranchReason{{Branch: a, Reason: "删除工作树失败"}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Enqueue(mergequeue.Item{Branch: b, Commit: commit('b'), Time: at.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if err := files.SaveQueue(root, q); err != nil {
		t.Fatal(err)
	}
	got, err := files.LoadQueue(root)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.State(), q.State()) {
		t.Fatalf("读回的队列不一致：\n%+v\n%+v", got.State(), q.State())
	}

	path := queuePath(root)
	data, _ := os.ReadFile(path)
	unknown := strings.Replace(string(data), `"main":`, `"extra": 1, "main":`, 1)
	if err := os.WriteFile(path, []byte(unknown), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := files.LoadQueue(root); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("未知字段应当报错，实际：%v", err)
	}

	broken := strings.Replace(string(data), commit('1'), commit('9'), 1)
	if err := os.WriteFile(path, []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := files.LoadQueue(root); err == nil || !strings.Contains(err.Error(), "合并队列状态损坏") {
		t.Fatalf("约束被破坏时应报告损坏，实际：%v", err)
	}
}
