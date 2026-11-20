package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	mergequeue "eucli-code-factory/internal/mergequeue/domain"
	spaceapp "eucli-code-factory/internal/space/app"
	space "eucli-code-factory/internal/space/domain"
)

type memQueues struct{ saved map[string]*mergequeue.Queue }

func (m *memQueues) LoadQueue(root string) (*mergequeue.Queue, error) {
	q, ok := m.saved[root]
	if !ok {
		return nil, errors.New("没有合并队列状态")
	}
	return q, nil
}

func (m *memQueues) SaveQueue(root string, q *mergequeue.Queue) error {
	m.saved[root] = q
	return nil
}

type fakeGit struct {
	heads map[string]string
}

func (g fakeGit) Head(_ context.Context, dir string) (string, error) {
	h, ok := g.heads[dir]
	if !ok {
		return "", errors.New("不是 git 仓库")
	}
	return h, nil
}

func testSpace(t *testing.T) spaceapp.Space {
	t.Helper()
	cfg, err := space.NewConfig("0123456789abcdef", "my-app", "main")
	if err != nil {
		t.Fatal(err)
	}
	return spaceapp.Space{Config: cfg, Layout: space.NewLayout(t.TempDir(), "my-app")}
}

func TestQueueInitializerRecordsMain(t *testing.T) {
	sp := testSpace(t)
	head := strings.Repeat("c", 40)
	queues := &memQueues{saved: map[string]*mergequeue.Queue{}}
	in := QueueInitializer{Queues: queues, Git: fakeGit{heads: map[string]string{sp.Layout.SourceRepo(): head}}}
	if err := in.InitSpace(context.Background(), sp); err != nil {
		t.Fatal(err)
	}
	q, err := queues.LoadQueue(sp.Layout.Root())
	if err != nil {
		t.Fatal(err)
	}
	if q.Main() != head || len(q.Items()) != 0 || len(q.Rounds()) != 0 || q.NextRound() != 1 {
		t.Fatalf("初始队列状态不对：%+v", q.State())
	}
}

func TestQueueInitializerFailsWithoutHead(t *testing.T) {
	sp := testSpace(t)
	queues := &memQueues{saved: map[string]*mergequeue.Queue{}}
	in := QueueInitializer{Queues: queues, Git: fakeGit{}}
	if err := in.InitSpace(context.Background(), sp); err == nil || !strings.Contains(err.Error(), "当前提交") {
		t.Fatalf("取不到当前提交时应报错，实际：%v", err)
	}
	if len(queues.saved) != 0 {
		t.Fatal("失败时不应写入队列状态")
	}
}
