// eucli-cf-console 是 eucli-code-factory-console 的后台小进程：
// 默认托管并直连同目录内置的 eucli-cfd 服务器，也支持在连接设置中切换为外部独立部署的 eucli-cfd。
package main

import (
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"eucli-code-factory/internal/console"
	"eucli-code-factory/internal/infra/cfdclient"
)

const requestTimeout = cfdclient.DefaultTimeout

func main() {
	if err := run(); err != nil {
		log.Printf("致命错误：%v", err)
		os.Exit(1)
	}
}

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

	var builtin console.BuiltinServer
	if bundled := console.LocateBundledServer(); bundled != "" {
		builtin = console.NewBuiltinManager(bundled, filepath.Join(dir, "server"), log.New(os.Stderr, "eucli-cf-console ", log.LstdFlags))
	}
	svc := console.NewServiceWithBuiltin(file, requestTimeout, builtin)
	defer func() {
		if err := svc.Close(); err != nil {
			log.Printf("停止内置服务器失败：%v", err)
		}
	}()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("监听本机端口失败：%w", err)
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-stop
		_ = ln.Close()
	}()
	err = console.Serve(ln, token, svc, os.Stdout)
	if errors.Is(err, net.ErrClosed) {
		return nil
	}
	return err
}
