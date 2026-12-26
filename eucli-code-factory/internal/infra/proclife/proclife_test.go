package proclife

import (
	"os"
	"os/exec"
	"testing"
)

func TestConfigureAndBindLifetime(t *testing.T) {
	if os.Getenv("PROCLIFE_HELPER") == "1" {
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestConfigureAndBindLifetime$")
	cmd.Env = append(os.Environ(), "PROCLIFE_HELPER=1")
	Configure(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatalf("启动辅助子进程失败：%v", err)
	}
	release, err := BindLifetime(cmd)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("绑定子进程生命周期失败：%v", err)
	}
	defer release()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("等待辅助子进程退出失败：%v", err)
	}
}
