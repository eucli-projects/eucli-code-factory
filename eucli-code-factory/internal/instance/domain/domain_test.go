package domain

import (
	"strings"
	"testing"

	space "eucli-code-factory/internal/space/domain"
)

func TestParseSuffix(t *testing.T) {
	for _, ok := range []string{"main", "integration", "012-storage", "a1-b2-c3"} {
		if _, err := ParseSuffix(ok); err != nil {
			t.Errorf("ParseSuffix(%q) 应成功：%v", ok, err)
		}
	}
	for _, bad := range []string{"", "Main", "a--b", "-a", "a-", "a_b", strings.Repeat("a", maxSuffixLen+1)} {
		if _, err := ParseSuffix(bad); err == nil {
			t.Errorf("ParseSuffix(%q) 应当失败", bad)
		}
	}
}

func TestPortsFor(t *testing.T) {
	cfg := space.PortConfig{Base: 20000, Step: 10, Slots: 100}

	r, err := PortsFor(cfg, 3, 2)
	if err != nil {
		t.Fatal(err)
	}
	if r != (PortRange{Base: 20030, Count: 2}) {
		t.Fatalf("PortsFor = %+v", r)
	}

	if _, err := PortsFor(cfg, 100, 1); err == nil {
		t.Error("槽位越界应当失败")
	}
	if _, err := PortsFor(cfg, -1, 1); err == nil {
		t.Error("负槽位应当失败")
	}
	if _, err := PortsFor(cfg, 3, 11); err == nil || !strings.Contains(err.Error(), "ports.step") {
		t.Errorf("端口数超过步长应当失败并指出 ports.step，实际：%v", err)
	}
}

func TestAdapterContext(t *testing.T) {
	l := space.NewLayout("root", "my-app")
	cfg := space.PortConfig{Base: 20000, Step: 10, Slots: 100}
	cell, _ := space.TaskCell("012-a", "x")

	c, err := AdapterContext(l, cell, 3, Suffix("012-x"), cfg, 2)
	if err != nil {
		t.Fatal(err)
	}
	if c.Worktree != l.Worktree(cell) || c.Runtime != l.Runtime(cell) || c.Shared != l.Shared() ||
		c.Suffix != "012-x" || c.PortBase != 20030 || c.PortCount != 2 {
		t.Fatalf("注入信息不对：%+v", c)
	}
	if c.Vars()["EUCLI_CF_DEPS_STORE"] != l.Shared().Deps {
		t.Fatalf("依赖仓库应为共享区 deps：%v", c.Vars())
	}

	if _, err := AdapterContext(l, cell, 3, Suffix("012-x"), cfg, 11); err == nil {
		t.Error("端口数超过步长应当失败")
	}
}
