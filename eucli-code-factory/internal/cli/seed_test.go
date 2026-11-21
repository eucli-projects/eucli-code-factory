package cli

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestSeedArgs(t *testing.T) {
	config := filepath.Join(t.TempDir(), "client.toml")
	for _, args := range [][]string{
		{"seed"},
		{"seed", "drop"},
		{"seed", "list", "extra"},
		{"seed", "update", "--unknown"},
		{"seed", "rebuild", "extra"},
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

func TestSeedCommands(t *testing.T) {
	fake := &fakeServer{}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	config := filepath.Join(t.TempDir(), "client.toml")
	if err := saveConfig(config, ClientConfig{Server: srv.URL, Key: "k"}); err != nil {
		t.Fatal(err)
	}
	run := func(v any, args ...string) {
		t.Helper()
		var out bytes.Buffer
		if code := Run(append([]string{"--config", config}, args...), &out); code != exitOK {
			t.Fatalf("%v：退出码 %d，输出：%s", args, code, out.String())
		}
		if err := json.Unmarshal(out.Bytes(), v); err != nil {
			t.Fatalf("%v：输出不是预期的 JSON：%s", args, out.String())
		}
	}

	var list []map[string]any
	run(&list, "seed", "list", "--space", testSpace)
	if len(list) != 1 || list[0]["number"] != float64(1) || list[0]["schemaVersion"] != float64(3) {
		t.Errorf("seed list 输出不对：%v", list)
	}
	var j map[string]any
	run(&j, "seed", "update", "--space", testSpace)
	if j["id"] != "j-2" || j["kind"] != "seed" {
		t.Errorf("seed update 输出不对：%v", j)
	}
	var rb map[string]any
	run(&rb, "seed", "rebuild", "--space", testSpace)
	if rb["id"] != "j-3" || rb["kind"] != "seed" {
		t.Errorf("seed rebuild 输出不对：%v", rb)
	}
	want := []string{
		"GET /v1/spaces/" + testSpace + "/seeds",
		"POST /v1/spaces/" + testSpace + "/seeds/update",
		"POST /v1/spaces/" + testSpace + "/seeds/rebuild",
	}
	if strings.Join(fake.requests, "\n") != strings.Join(want, "\n") {
		t.Fatalf("请求不对：%v", fake.requests)
	}
}
