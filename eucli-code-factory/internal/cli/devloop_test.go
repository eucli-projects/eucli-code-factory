package cli

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestDevLoopArgs(t *testing.T) {
	config := filepath.Join(t.TempDir(), "client.toml")
	for _, args := range [][]string{
		{"data"},
		{"data", "drop"},
		{"data", "seed", "012-a/x", "extra"},
		{"instance"},
		{"instance", "restart"},
		{"instance", "start", "--unknown"},
		{"instance", "stop", "012-a/x", "extra"},
	} {
		var out bytes.Buffer
		if code := Run(append([]string{"--config", config}, args...), &out); code != exitFailed {
			t.Errorf("%v：退出码 %d，应为 %d", args, code, exitFailed)
		}
		var res map[string]string
		if err := json.Unmarshal(out.Bytes(), &res); err != nil || res["status"] != "failed" || res["reason"] == "" {
			t.Errorf("%v：应输出失败原因，实际：%s", args, out.String())
		}
	}
}

func TestDevLoopCommands(t *testing.T) {
	fake := &fakeServer{}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	config := filepath.Join(t.TempDir(), "client.toml")
	if err := saveConfig(config, ClientConfig{Server: srv.URL, Key: "k"}); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) map[string]any {
		t.Helper()
		var out bytes.Buffer
		if code := Run(append([]string{"--config", config}, args...), &out); code != exitOK {
			t.Fatalf("%v：退出码 %d，输出：%s", args, code, out.String())
		}
		var res map[string]any
		if err := json.Unmarshal(out.Bytes(), &res); err != nil {
			t.Fatalf("%v：输出不是预期的 JSON：%s", args, out.String())
		}
		return res
	}

	if j := run("data", "seed", "--space", testSpace, "012-a/x"); j["id"] != "j-2" || j["kind"] != "data-seed" {
		t.Errorf("data seed 输出不对：%v", j)
	}
	if j := run("instance", "start", "--seed", "--space", testSpace, "012-a/x"); j["id"] != "j-3" || j["kind"] != "instance-start" {
		t.Errorf("instance start 输出不对：%v", j)
	}
	if j := run("instance", "stop", "--space", testSpace, "012-a/x"); j["id"] != "j-4" || j["kind"] != "instance-stop" {
		t.Errorf("instance stop 输出不对：%v", j)
	}
	want := []string{
		"POST /v1/spaces/" + testSpace + "/branches/data/seed",
		"POST /v1/spaces/" + testSpace + "/branches/instance/start",
		"POST /v1/spaces/" + testSpace + "/branches/instance/stop",
	}
	if strings.Join(fake.requests, "\n") != strings.Join(want, "\n") {
		t.Fatalf("请求不对：%v", fake.requests)
	}
	if !strings.Contains(fake.bodies[1], `"seed":true`) {
		t.Fatalf("instance start --seed 应携带 seed=true：%s", fake.bodies[1])
	}
}
