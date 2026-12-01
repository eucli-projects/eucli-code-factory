// eucli-cf-console 是 eucli-code-factory-console 的后台小进程：保管服务器连接，把界面的请求转交 eucli-cfd。
package main

import (
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"

	"eucli-code-factory/internal/console"
	"eucli-code-factory/internal/infra/cfdclient"
)

// requestTimeout 是转交服务器的单次请求超时：创建开发空间（克隆）与开分支同步执行，与命令行使用同一上限。
const requestTimeout = cfdclient.DefaultTimeout

func main() {
	if err := run(); err != nil {
		log.Printf("致命错误：%v", err)
		os.Exit(1)
	}
}

// run 读启动环境、准备数据目录并开始服务。
func run() error {
	token := strings.TrimSpace(os.Getenv("FW_APP_SESSION_TOKEN"))
	if token == "" {
		return errors.New("缺少环境变量 FW_APP_SESSION_TOKEN")
	}
	data := strings.TrimSpace(os.Getenv("FW_APP_DATA_DIR"))
	if data == "" {
		return errors.New("缺少环境变量 FW_APP_DATA_DIR")
	}
	dir, err := filepath.Abs(data)
	if err != nil {
		return fmt.Errorf("无法确定数据目录 %s 的绝对路径：%w", data, err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建数据目录 %s 失败：%w", dir, err)
	}
	file := console.NewConnectionFile(filepath.Join(dir, "connection.toml"))
	svc := console.NewService(file, requestTimeout)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("监听本机端口失败：%w", err)
	}
	return console.Serve(ln, token, svc, os.Stdout)
}
