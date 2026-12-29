//go:build !windows

// Package proclife 提供子进程无窗口配置与随父进程退出的生命周期绑定。
package proclife

import "os/exec"

// Configure 在非 Windows 平台无需额外设置。
func Configure(*exec.Cmd) {}

// BindLifetime 在非 Windows 平台不绑定作业对象：子进程通过关闭标准输入或显式结束退出。
func BindLifetime(*exec.Cmd) (func(), error) { return func() {}, nil }
