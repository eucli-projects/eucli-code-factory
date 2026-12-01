package app

import (
	"reflect"
	"testing"

	port "eucli-code-factory/internal/port/domain"
)

type memStore struct {
	table *port.Table
	saves int
}

func (m *memStore) LoadPorts() (*port.Table, error) {
	restored, err := port.RestoreTable(m.table.State())
	return restored, err
}

func (m *memStore) SavePorts(t *port.Table) error {
	m.table = t
	m.saves++
	return nil
}

func newService(free func(int) bool) (*Service, *memStore) {
	st := &memStore{table: port.NewTable()}
	return New(Deps{Store: st, Range: port.Range{From: 20000, To: 20099}, Free: free}), st
}

func TestEnsureReleaseAndQueries(t *testing.T) {
	occupied := map[int]bool{}
	s, st := newService(func(p int) bool { return !occupied[p] })

	got, err := s.Ensure("sp", "012-a/x", []string{"web"})
	if err != nil {
		t.Fatal(err)
	}
	if got["web"] != 20000 || st.saves != 1 {
		t.Fatalf("首次分配不对：%v，保存 %d 次", got, st.saves)
	}
	// 没有变化时不写盘。
	if _, err := s.Ensure("sp", "012-a/x", []string{"web"}); err != nil || st.saves != 1 {
		t.Fatalf("没有变化时不应保存：%v，保存 %d 次", err, st.saves)
	}
	occupied[20000] = true
	got, err = s.Ensure("sp", "012-a/x", []string{"web"})
	if err != nil || got["web"] == 20000 {
		t.Fatalf("被占用的端口应换新：%v，%v", got, err)
	}

	of, _ := s.Of("sp", "012-a/x")
	if !reflect.DeepEqual(of, got) {
		t.Fatalf("Of = %v，应为 %v", of, got)
	}
	space, _ := s.OfSpace("sp")
	if !reflect.DeepEqual(space, map[string]map[string]int{"012-a/x": got}) {
		t.Fatalf("OfSpace = %v", space)
	}

	released, err := s.Release("sp", "012-a/x")
	if err != nil || !reflect.DeepEqual(released, got) {
		t.Fatalf("Release = %v，%v", released, err)
	}
	if of, _ := s.Of("sp", "012-a/x"); len(of) != 0 {
		t.Fatalf("释放后不应再有端口：%v", of)
	}
	saves := st.saves
	if _, err := s.Release("sp", "012-a/x"); err != nil || st.saves != saves {
		t.Fatalf("没有可释放的端口时不应保存：%v", err)
	}
}
