package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"eucli-code-factory/internal/api"
	"eucli-code-factory/internal/infra/serviceprofile"
	"eucli-code-factory/internal/infra/store"
)

func TestInitializeWritesProfileAndConfig(t *testing.T) {
	dir := t.TempDir()
	got, err := initialize(dir, initialization{Listen: "127.0.0.1:47100"})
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

	if _, err := store.NewServerData(dir).LoadServerConfig(); err != nil {
		t.Fatalf("服务器配置读取失败：%v", err)
	}
	if !store.NewServerData(dir).Initialized() {
		t.Fatal("初始化后应报告已初始化")
	}
}

func TestInitializeRejectsBadInputWithoutWriting(t *testing.T) {
	cases := map[string]initialization{
		"监听地址不是本机": {Listen: "0.0.0.0:47100"},
		"端口越界":     {Listen: "127.0.0.1:0"},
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

func TestFirstServeInitializesAndReadyLine(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "data")
	if store.NewServerData(dir).Initialized() {
		t.Fatal("前置条件：数据目录应为空")
	}
	created, err := initialize(dir, initialization{Listen: defaultListen})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, serviceprofile.FileName)); err != nil {
		t.Fatalf("首次初始化应写出服务画像：%v", err)
	}
	if created.Key == "" {
		t.Fatal("首次初始化应把 Key 交回调用方")
	}

	var buf bytes.Buffer
	if err := writeReadyLine(&buf, "127.0.0.1:54321"); err != nil {
		t.Fatal(err)
	}
	var frame struct {
		Type       string `json:"type"`
		Server     string `json:"server"`
		Listen     string `json:"listen"`
		APIVersion string `json:"apiVersion"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &frame); err != nil {
		t.Fatalf("就绪行不是合法 JSON：%v（%s）", err, buf.String())
	}
	if frame.Type != "ready" || frame.Server != "http://127.0.0.1:54321" || frame.APIVersion != api.APIVersion {
		t.Fatalf("就绪行内容不对：%+v", frame)
	}
}
