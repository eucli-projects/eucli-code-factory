package main

import (
	"crypto/rand"
	"flag"
	"fmt"
	"net"
	"strconv"

	"eucli-code-factory/internal/infra/datadir"
	"eucli-code-factory/internal/infra/httpapi"
	"eucli-code-factory/internal/infra/serviceprofile"
	"eucli-code-factory/internal/infra/store"
)

// 首次自动初始化使用的默认口径，与 setup 的默认参数一致。
const defaultListen = "127.0.0.1:9371"

func listenPort(listen string) int {
	_, p, err := net.SplitHostPort(listen)
	if err != nil {
		return 0
	}
	value, err := strconv.Atoi(p)
	if err != nil {
		return 0
	}
	return value
}

func setup(args []string) error {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	dir := dataFlag(fs)
	listen := fs.String("listen", defaultListen, "监听地址，只能是本机地址")
	if err := parse(fs, args); err != nil {
		return err
	}
	resolved, err := datadir.Resolve(*dir)
	if err != nil {
		return err
	}
	if store.NewServerData(resolved).Initialized() {
		return fmt.Errorf("服务器已在 %s 初始化；需要更换 Key 时使用 eucli-cfd reset-key", resolved)
	}
	initialized, err := initialize(resolved, initialization{Listen: *listen})
	if err != nil {
		return err
	}
	return printJSON(map[string]string{
		"status": "ok",
		"data":   resolved,
		"server": "http://" + initialized.Listen,
		"key":    initialized.Key,
		"note":   "Key 保存在数据目录的 service-profile.json 中；客户端可用 eucli-cf client set key 配置",
	})
}

type initialization struct {
	Listen string
}

type initialized struct {
	Listen string
	Key    string
}

// initialize 生成服务画像与服务器配置，是首次启动的唯一初始化入口。
func initialize(dir string, in initialization) (initialized, error) {
	if err := httpapi.ValidateListen(in.Listen); err != nil {
		return initialized{}, err
	}
	listenOn := listenPort(in.Listen)
	if err := serviceprofile.ValidatePort(listenOn); err != nil {
		return initialized{}, fmt.Errorf("监听地址 %q 的端口不合法：%w", in.Listen, err)
	}
	key, err := newKey()
	if err != nil {
		return initialized{}, err
	}
	if err := serviceprofile.Save(dir, serviceprofile.Profile{Port: listenOn, Key: key}); err != nil {
		return initialized{}, err
	}
	if err := store.NewServerData(dir).SaveServerConfig(store.ServerConfig{}); err != nil {
		return initialized{}, err
	}
	return initialized{Listen: fmt.Sprintf("127.0.0.1:%d", listenOn), Key: key}, nil
}

func resetKey(args []string) error {
	fs := flag.NewFlagSet("reset-key", flag.ContinueOnError)
	dir := dataFlag(fs)
	if err := parse(fs, args); err != nil {
		return err
	}
	resolved, err := datadir.Resolve(*dir)
	if err != nil {
		return err
	}
	profile, err := serviceprofile.Load(resolved)
	if err != nil {
		return err
	}
	key, err := newKey()
	if err != nil {
		return err
	}
	profile.Key = key
	if err := serviceprofile.Save(resolved, profile); err != nil {
		return err
	}
	return printJSON(map[string]string{
		"status": "ok",
		"key":    key,
		"data":   resolved,
		"note":   "旧 Key 已失效；正在运行的服务器需要重启后才使用新 Key",
	})
}

func newKey() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("生成 Key 失败：%w", err)
	}
	return httpapi.NewKey(b), nil
}
