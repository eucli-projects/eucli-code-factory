//go:build !windows

package process

import (
	"os/exec"
	"syscall"
)

// shellCommand 通过 /bin/sh 执行命令行。
func shellCommand(command string) *exec.Cmd {
	return exec.Command("/bin/sh", "-c", command)
}

// configure 让子进程自成一个进程组，便于结束整棵进程树。
func configure(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// tree 用进程组管理整棵进程树。
type tree struct {
	pgid int
}

func attachTree(cmd *exec.Cmd) (*tree, error) { return &tree{pgid: cmd.Process.Pid}, nil }

func (t *tree) kill()    { _ = syscall.Kill(-t.pgid, syscall.SIGKILL) }
func (t *tree) release() {}
