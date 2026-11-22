package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTaskCommands(t *testing.T) {
	var method, path, query, body string
	var status int
	var respBody string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		method, path, query, body = r.Method, r.URL.Path, r.URL.RawQuery, string(raw)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(respBody))
	}))
	defer srv.Close()

	cfgPath := filepath.Join(t.TempDir(), "client.toml")
	if err := saveConfig(cfgPath, ClientConfig{Server: srv.URL, Key: "k"}); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (int, map[string]any) {
		var out bytes.Buffer
		code := Run(append([]string{"--config", cfgPath}, args...), &out)
		var v map[string]any
		_ = json.Unmarshal(out.Bytes(), &v)
		return code, v
	}

	status, respBody = http.StatusCreated, `{"name":"001-sync-engine","number":1,"status":"active","path":"E:\\demo\\management\\tasks\\001-sync-engine"}`
	code, res := run("task", "new", "--space", testSpace, "sync-engine")
	if code != exitOK || res["name"] != "001-sync-engine" || method != http.MethodPost || path != "/v1/spaces/"+testSpace+"/tasks" || !strings.Contains(body, `"sync-engine"`) {
		t.Fatalf("task new 异常：code=%d res=%v req=(%s %s %s)", code, res, method, path, body)
	}

	status, respBody = http.StatusOK, `{"tasks":[]}`
	code, res = run("task", "list", "--space", testSpace)
	if code != exitOK || method != http.MethodGet || path != "/v1/spaces/"+testSpace+"/tasks" || query != "status=active" {
		t.Fatalf("task list 异常：code=%d req=(%s %s?%s)", code, method, path, query)
	}

	status, respBody = http.StatusOK, `{"name":"001-sync-engine","number":1,"status":"archived","path":"E:\\demo\\management\\archive\\001-sync-engine"}`
	code, res = run("task", "archive", "--space", testSpace, "001-sync-engine")
	if code != exitOK || res["status"] != "archived" || method != http.MethodPost || path != "/v1/spaces/"+testSpace+"/tasks/archive" {
		t.Fatalf("task archive 异常：code=%d res=%v req=(%s %s)", code, res, method, path)
	}
}
