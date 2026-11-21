package main

import (
	"os"
	"path/filepath"
	"testing"

	"eucli-code-factory/internal/infra/serviceprofile"
	"eucli-code-factory/internal/infra/store"
)

func TestInitializeWritesProfileAndConfig(t *testing.T) {
	dir := t.TempDir()
	got, err := initialize(dir, initialization{Listen: "127.0.0.1:47100", MaxBuilds: 3, RoundDelay: 7})
	if err != nil {
		t.Fatal(err)
	}
	if got.Listen != "127.0.0.1:47100" || len(got.Key) != 64 {
		t.Fatalf("初始化结果不对：%+v", got)
	}

	profile, err := serviceprofile.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if profile.Port != 47100 || profile.Key != got.Key {
		t.Fatalf("画像与初始化结果不一致：%+v", profile)
	}

	cfg, err := store.NewServerData(dir).LoadServerConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MaxBuilds != 3 || cfg.RoundDelay != 7 {
		t.Fatalf("服务器配置不一致：%+v", cfg)
	}
	if !store.NewServerData(dir).Initialized() {
		t.Fatal("初始化后应报告已初始化")
	}
}

func TestInitializeRejectsBadInputWithoutWriting(t *testing.T) {
	cases := map[string]initialization{
		"监听地址不是本机": {Listen: "0.0.0.0:47100", MaxBuilds: 2},
		"端口越界":     {Listen: "127.0.0.1:0", MaxBuilds: 2},
		"构建上限非法":   {Listen: "127.0.0.1:47100", MaxBuilds: 0},
		"凑批时间为负":   {Listen: "127.0.0.1:47100", MaxBuilds: 2, RoundDelay: -1},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if _, err := initialize(dir, in); err == nil {
				t.Fatalf("%s 应被拒绝：%+v", name, in)
			}
			if store.NewServerData(dir).Initialized() || serviceprofile.Exists(dir) {
				t.Fatal("输入不合法时不应落盘")
			}
		})
	}
}

func TestListenPort(t *testing.T) {
	if got := listenPort("127.0.0.1:47100"); got != 47100 {
		t.Fatalf("listenPort = %d", got)
	}
	for _, bad := range []string{"127.0.0.1", "127.0.0.1:abc", ""} {
		if got := listenPort(bad); got != 0 {
			t.Fatalf("%q 应返回 0，实际 %d", bad, got)
		}
	}
}

// 首次启动以程序目录为数据目录，且不需要事先 setup 就能生成一整套数据。
func TestFirstServeInitializes(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "data")
	if store.NewServerData(dir).Initialized() {
		t.Fatal("前置条件：数据目录应为空")
	}
	created, err := initialize(dir, initialization{Listen: defaultListen, MaxBuilds: defaultMaxBuilds, RoundDelay: defaultRoundDelay})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, serviceprofile.FileName)); err != nil {
		t.Fatalf("首次初始化应写出服务画像：%v", err)
	}
	if created.Key == "" {
		t.Fatal("首次初始化应把 Key 交回调用方用于显示一次")
	}
}
