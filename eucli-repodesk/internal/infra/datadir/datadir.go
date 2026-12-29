// Package datadir 确定服务器数据目录。
//
// 数据目录默认跟随服务器程序所在目录（<程序目录>\data）：宿主启动服务时不设置工作目录，进程继承宿主自己的
// 工作目录，所以只用相对路径会把数据写到宿主目录下，与平台读取的安装目录不是一处。显式传入 --data 时以
// 传入值为准（相对路径按工作目录解析），便于测试与多实例。
package datadir

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// RelativeToExecutable 是默认数据目录相对程序目录的位置。
const RelativeToExecutable = "data"

// Resolve 解析数据目录：给定值非空时以它为准，否则取程序目录下的 data。
func Resolve(given string) (string, error) {
	value := strings.TrimSpace(given)
	if value != "" {
		abs, err := filepath.Abs(value)
		if err != nil {
			return "", fmt.Errorf("确定数据目录 %s 失败：%w", value, err)
		}
		return abs, nil
	}
	executable, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("定位服务器程序失败：%w", err)
	}
	resolved, err := filepath.EvalSymlinks(executable)
	if err != nil {
		return "", fmt.Errorf("解析服务器程序路径 %s 失败：%w", executable, err)
	}
	return filepath.Join(filepath.Dir(resolved), RelativeToExecutable), nil
}
