// eucli-cfd 是 eucli-code-factory 的服务器：协议规则的唯一执行者。
package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	branchapp "eucli-code-factory/internal/branch/app"
	feedbackapp "eucli-code-factory/internal/feedback/app"
	"eucli-code-factory/internal/infra/datadir"
	"eucli-code-factory/internal/infra/git"
	"eucli-code-factory/internal/infra/httpapi"
	"eucli-code-factory/internal/infra/oslock"
	"eucli-code-factory/internal/infra/repoadapter"
	"eucli-code-factory/internal/infra/serviceprofile"
	"eucli-code-factory/internal/infra/store"
	instanceapp "eucli-code-factory/internal/instance/app"
	jobapp "eucli-code-factory/internal/job/app"
	job "eucli-code-factory/internal/job/domain"
	mergequeueapp "eucli-code-factory/internal/mergequeue/app"
	mergequeue "eucli-code-factory/internal/mergequeue/domain"
	spaceapp "eucli-code-factory/internal/space/app"
	space "eucli-code-factory/internal/space/domain"
	taskapp "eucli-code-factory/internal/task/app"
)

// version 是服务器版本，发布时通过 -ldflags 注入。
var version = "0.1.0-dev"

// 首次自动初始化使用的默认口径，与 setup 的默认参数一致。
const (
	defaultListen     = "127.0.0.1:9371"
	defaultMaxBuilds  = 2
	defaultRoundDelay = 0
)

const usage = `用法：
  eucli-cfd setup     [--data 目录] [--listen 127.0.0.1:9371] [--max-builds 2] [--round-delay 0]
                      初始化服务器，生成 Key；数据目录默认是程序目录下的 data
  eucli-cfd serve     [--data 目录]   运行服务器；尚未初始化时自动初始化并显示一次 Key
  eucli-cfd reset-key [--data 目录]   重新生成 Key
  eucli-cfd version`

func main() {
	if len(os.Args) < 2 {
		fail(errors.New(usage))
	}
	var err error
	switch cmd, args := os.Args[1], os.Args[2:]; cmd {
	case "setup":
		err = setup(args)
	case "serve":
		err = serve(args)
	case "reset-key":
		err = resetKey(args)
	case "version":
		err = printJSON(map[string]string{"version": version})
	default:
		err = fmt.Errorf("未知命令 %q\n%s", cmd, usage)
	}
	if err != nil {
		fail(err)
	}
}

func fail(err error) {
	_ = printJSON(map[string]string{"status": "failed", "reason": err.Error()})
	os.Exit(1)
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func dataFlag(fs *flag.FlagSet) *string {
	return fs.String("data", "", "服务器数据目录；留空时取程序目录下的 data")
}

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

func parse(fs *flag.FlagSet, args []string) error {
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("%w\n%s", err, usage)
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("多余的参数 %v\n%s", fs.Args(), usage)
	}
	return nil
}

func setup(args []string) error {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	dir := dataFlag(fs)
	listen := fs.String("listen", "127.0.0.1:9371", "监听地址，只能是本机地址")
	maxBuilds := fs.Int("max-builds", 2, "同时运行的构建数量上限")
	roundDelay := fs.Int("round-delay", 0, "合并队列的凑批时间（秒）")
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
	return printJSON(map[string]string{"status": "ok", "key": key,
		"data": resolved,
		"note": "旧 Key 已失效；正在运行的服务器需要重启后才使用新 Key"})
}

func serve(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	dir := dataFlag(fs)
	if err := parse(fs, args); err != nil {
		return err
	}
	logger := log.New(os.Stderr, "eucli-cfd ", log.LstdFlags)
	resolved, err := datadir.Resolve(*dir)
	if err != nil {
		return err
	}
	// 首次启动：自动初始化并显示一次 Key，让「装了就能启动」。此后 Key 的权威是服务画像，
	// 平台连接信息面板可查看；换 Key 用 reset-key。
	if !store.NewServerData(resolved).Initialized() {
		created, err := initialize(resolved, initialization{Listen: defaultListen, MaxBuilds: defaultMaxBuilds, RoundDelay: defaultRoundDelay})
		if err != nil {
			return fmt.Errorf("首次启动自动初始化失败：%w", err)
		}
		logger.Printf("首次启动已完成初始化，Key %s（仅显示这一次；可用 eucli-cfd reset-key 更换，平台连接信息可查看）", created.Key)
	}
	data := store.NewServerData(resolved)
	cfg, err := data.LoadServerConfig()
	if errors.Is(err, store.ErrNoServerConfig) {
		return fmt.Errorf("%w；请先执行 eucli-cfd setup", err)
	}
	if err != nil {
		return err
	}
	// 服务画像是端口与钥匙的唯一权威：平台按同一位置读写它，半途改动需要重启才生效。
	profile, err := serviceprofile.Load(resolved)
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("找不到服务画像 %s：请先执行 eucli-cfd setup", serviceprofile.Path(resolved))
	}
	if err != nil {
		return err
	}
	listen := fmt.Sprintf("127.0.0.1:%d", profile.Port)
	if err := httpapi.ValidateListen(listen); err != nil {
		return err
	}
	roundDelay := mergequeue.RoundDelay(cfg.RoundDelay)
	if err := roundDelay.Validate(); err != nil {
		return fmt.Errorf("%w；请修改数据目录 %s 中服务器配置的 round-delay", err, data.Dir())
	}

	ctx := context.Background()
	gitClient, err := git.New(ctx)
	if err != nil {
		return err
	}
	jobs, err := jobapp.NewManager(data, job.Limits{MaxBuilds: cfg.MaxBuilds}, time.Now, newJobID, logger.Printf)
	if err != nil {
		return err
	}
	defer jobs.Shutdown()

	files, dirs, runner := store.SpaceFiles{}, store.Dirs{}, repoadapter.Runner{}
	spaces := spaceapp.New(spaceapp.Deps{
		Git: gitClient, Files: files, Dirs: dirs, Directory: data,
		Lock:      lockFile,
		NewID:     newSpaceID,
		Canonical: store.Canonical,
		Initializers: []spaceapp.Initializer{
			branchapp.RegistryInitializer{Registries: files},
			mergequeueapp.QueueInitializer{Queues: files, Git: gitClient},
		},
	})
	timeouts := instanceapp.DefaultTimeouts()
	steps := instanceapp.NewSteps(runner, dirs, jobs.AcquireBuild, timeouts)
	tester := instanceapp.NewTester(steps)
	branches := branchapp.New(branchapp.Deps{
		Spaces: spaces, Registries: files, Git: gitClient, Adapter: runner,
		Tester:      tester,
		Dirs:        dirs,
		RetireGuard: mergequeueapp.RetireGuard{Spaces: spaces, Queues: files},
		Now:         time.Now, DepsTimeout: timeouts.Deps,
	})
	queue := mergequeueapp.New(mergequeueapp.Deps{
		Spaces: spaces, Queues: files, Git: queueGit{gitClient}, Branches: branches,
		Manifests: runner, Tester: tester, Now: time.Now,
	})
	scheduler := mergequeueapp.NewScheduler(queue, roundJobs{jobs}, roundDelay.Duration(), logger.Printf)
	defer scheduler.Close()
	feedbackSvc := feedbackapp.New(data, version, func(cwd string) (string, string, string) {
		loc, err := spaces.Resolve(cwd)
		if err != nil {
			return "", "", ""
		}
		var br string
		if loc.Area == spaceapp.AreaBranch {
			br = loc.Task + "/" + loc.Topic
		}
		return loc.Registration.ID.String(), loc.Registration.Root, br
	}, time.Now)
	tasks := taskapp.New(taskapp.Deps{Spaces: spaces, Branches: branches, Dirs: dirs})
	handler, err := httpapi.New(httpapi.Deps{Spaces: spaces, Branches: branches, Tasks: tasks, Queue: queue, Scheduler: scheduler,
		Jobs: jobs, Feedback: feedbackSvc}, version, fmt.Sprintf("%s（%s）", gitClient.Path(), gitClient.Version())).Handler(httpapi.HashKey(profile.Key))
	if err != nil {
		return err
	}
	registered, err := spaces.List()
	if err != nil {
		return err
	}
	ids := make([]space.ID, 0, len(registered))
	for _, reg := range registered {
		ids = append(ids, reg.ID)
	}

	server := &http.Server{Addr: listen, Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- server.ListenAndServe() }()
	logger.Printf("版本 %s，监听 %s，数据目录 %s，git %s %s，凑批时间 %d 秒", version, listen, resolved,
		gitClient.Path(), gitClient.Version(), cfg.RoundDelay)
	scheduler.Resume(ids)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	select {
	case err := <-errc:
		return fmt.Errorf("服务器停止：%w", err)
	case sig := <-stop:
		logger.Printf("收到 %s，正在停止", sig)
	}
	shutdownCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return server.Shutdown(shutdownCtx)
}

func lockFile(path string) (io.Closer, error) {
	l, err := oslock.TryLock(path)
	if err != nil {
		return nil, err
	}
	return l, nil
}

func newKey() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("生成 Key 失败：%w", err)
	}
	return httpapi.NewKey(b), nil
}

func newSpaceID() (space.ID, error) {
	var b [space.IDBytes]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return space.NewID(b), nil
}

func newJobID() (job.ID, error) {
	var b [job.IDBytes]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return job.NewID(b), nil
}
