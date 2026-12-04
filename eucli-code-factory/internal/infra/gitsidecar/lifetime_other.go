//go:build !windows

package gitsidecar

import "os/exec"

// configure 在非 Windows 平台无需额外设置：子进程在标准输入关闭时自行退出。
func configure(*exec.Cmd) {}

// bindLifetime 在非 Windows 平台不绑定生命周期：服务器正常关闭时经 Close 结束子进程。
func bindLifetime(*exec.Cmd) (func(), error) { return func() {}, nil }
