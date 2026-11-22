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
	job "eucli-code-factory/internal/job/domain"
	mergequeue "eucli-code-factory/internal/mergequeue/domain"
)

// 首次自动初始化使用的默认口径，与 setup 的默认参数一致。
const (
	defaultListen     = "127.0.0.1:9371"
	defaultMaxBuilds  = 2
	defaultRoundDelay = 0
)

// listenPort 从监听地址取出端口：端口与钥匙一起进服务画像，是运行期的唯一权威。
func listenPort(listen string) int {
	_, port, err := net.SplitHostPort(listen)
	if err != nil {
		return 0
	}
	value, err := strconv.Atoi(port)
	if err != nil {
		return 0
	}
	return value
}

func setup(args []string) error {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	dir := dataFlag(fs)
	listen := fs.String("listen", defaultListen, "监听地址，只能是本机地址")
	maxBuilds := fs.Int("max-builds", defaultMaxBuilds, "同时运行的构建数量上限")
	roundDelay := fs.Int("round-delay", defaultRoundDelay, "合并队列的凑批时间（秒）")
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
	initialized, err := initialize(resolved, initialization{Listen: *listen, MaxBuilds: *maxBuilds, RoundDelay: *roundDelay})
	if err != nil {
		return err
	}
	return printJSON(map[string]string{
		"status": "ok",
		"data":   resolved,
		"server": "http://" + initialized.Listen,
		"key":    initialized.Key,
		"note":   "Key 由服务画像承载，平台可在连接信息中查看；客户端用 eucli-cf client set key 配置",
	})
}

// initialization 是一次初始化的输入；Listen 只取端口，监听地址固定本机回环。
type initialization struct {
	Listen     string
	MaxBuilds  int
	RoundDelay int
}

// initialized 是一次初始化的结果。
type initialized struct {
	Listen string
	Key    string
}

// initialize 生成服务画像与服务器配置，是首次启动的唯一初始化入口。
//
// 画像与配置都是新建文件，先全部校验再落盘，避免留下半套数据。
func initialize(dir string, in initialization) (initialized, error) {
	if err := httpapi.ValidateListen(in.Listen); err != nil {
		return initialized{}, err
	}
	if err := (job.Limits{MaxBuilds: in.MaxBuilds}).Validate(); err != nil {
		return initialized{}, err
	}
	if err := mergequeue.RoundDelay(in.RoundDelay).Validate(); err != nil {
		return initialized{}, err
	}
	port := listenPort(in.Listen)
	if err := serviceprofile.ValidatePort(port); err != nil {
		return initialized{}, fmt.Errorf("监听地址 %q 的端口不合法：%w", in.Listen, err)
	}
	key, err := newKey()
	if err != nil {
		return initialized{}, err
	}
	if err := serviceprofile.Save(dir, serviceprofile.Profile{Port: port, Key: key}); err != nil {
		return initialized{}, err
	}
	if err := store.NewServerData(dir).SaveServerConfig(store.ServerConfig{MaxBuilds: in.MaxBuilds, RoundDelay: in.RoundDelay}); err != nil {
		return initialized{}, err
	}
	return initialized{Listen: fmt.Sprintf("127.0.0.1:%d", port), Key: key}, nil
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
