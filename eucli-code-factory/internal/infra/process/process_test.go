package process

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// 测试进程通过环境变量切换成各种辅助角色。
const helperEnv = "EUCLI_PROCESS_HELPER"

func TestMain(m *testing.M) {
	switch os.Getenv(helperEnv) {
	case "":
		os.Exit(m.Run())
	case "exit3":
		fmt.Print("out")
		fmt.Fprint(os.Stderr, "err")
		os.Exit(3)
	case "spawn-and-sleep":
		spawnHeartbeat()
		time.Sleep(time.Minute)
	case "spawn-and-exit":
		spawnHeartbeat()
		os.Exit(0)
	case "heartbeat":
		file := os.Getenv("HEARTBEAT_FILE")
		for i := 0; ; i++ {
			_ = os.WriteFile(file, []byte(strconv.Itoa(i)), 0o644)
			time.Sleep(50 * time.Millisecond)
		}
	}
}

// spawnHeartbeat 启动一个持续写心跳文件的孙进程，并把它的 pid 写入 PID_FILE。
func spawnHeartbeat() {
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), helperEnv+"=heartbeat")
	if err := cmd.Start(); err != nil {
		panic(err)
	}
	_ = os.WriteFile(os.Getenv("PID_FILE"), []byte(strconv.Itoa(cmd.Process.Pid)), 0o644)
}

func helper(role string, extra ...string) Spec {
	return Spec{Program: os.Args[0], Env: append([]string{helperEnv + "=" + role}, extra...)}
}

func TestRunCapturesOutputAndExitCode(t *testing.T) {
	res, err := Run(context.Background(), helper("exit3"))
	if err != nil {
		t.Fatal(err)
	}
	if res.ExitCode != 3 || string(res.Stdout) != "out" || string(res.Stderr) != "err" {
		t.Fatalf("结果不对：退出码 %d，stdout %q，stderr %q", res.ExitCode, res.Stdout, res.Stderr)
	}
}

func TestRunShell(t *testing.T) {
	command := "echo hello"
	res, err := Run(context.Background(), Spec{Shell: command, Env: []string{"EUCLI_X=1"}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(res.Stdout)) != "hello" || res.ExitCode != 0 {
		t.Fatalf("shell 输出 %q，退出码 %d", res.Stdout, res.ExitCode)
	}
}

func TestRunRejectsAmbiguousSpec(t *testing.T) {
	if _, err := Run(context.Background(), Spec{Program: "a", Shell: "b"}); err == nil {
		t.Error("同时提供 Program 与 Shell 应当失败")
	}
	if _, err := Run(context.Background(), Spec{}); err == nil {
		t.Error("两者都不提供应当失败")
	}
}

func TestTimeoutKillsWholeTree(t *testing.T) {
	dir := t.TempDir()
	beat, pidFile := filepath.Join(dir, "beat"), filepath.Join(dir, "pid")
	spec := helper("spawn-and-sleep", "HEARTBEAT_FILE="+beat, "PID_FILE="+pidFile)
	spec.Timeout = 1500 * time.Millisecond

	_, err := Run(context.Background(), spec)
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("应当超时，实际：%v", err)
	}
	if alive(t, beat) {
		t.Fatal("超时后孙进程仍在运行，进程树没有被结束")
	}
}

func TestBackgroundChildSurvivesNormalExit(t *testing.T) {
	dir := t.TempDir()
	beat, pidFile := filepath.Join(dir, "beat"), filepath.Join(dir, "pid")
	res, err := Run(context.Background(), helper("spawn-and-exit", "HEARTBEAT_FILE="+beat, "PID_FILE="+pidFile))
	if err != nil || res.ExitCode != 0 {
		t.Fatalf("进程应正常退出：%v，退出码 %d", err, res.ExitCode)
	}
	defer killPid(t, pidFile)
	if !alive(t, beat) {
		t.Fatal("进程正常退出后，留在后台的子进程不应被结束")
	}
}

// alive 判断心跳文件是否仍在更新。
func alive(t *testing.T, beat string) bool {
	t.Helper()
	time.Sleep(300 * time.Millisecond)
	first, _ := os.ReadFile(beat)
	time.Sleep(400 * time.Millisecond)
	second, _ := os.ReadFile(beat)
	return len(first) > 0 && string(first) != string(second)
}

func killPid(t *testing.T, pidFile string) {
	t.Helper()
	data, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := strconv.Atoi(string(data))
	p, err := os.FindProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	_ = p.Kill()
	if runtime.GOOS != "windows" {
		_, _ = p.Wait()
	}
}
