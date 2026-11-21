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
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	branchapp "eucli-code-factory/internal/branch/app"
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
	seedapp "eucli-code-factory/internal/seed/app"
	spaceapp "eucli-code-factory/internal/space/app"
	space "eucli-code-factory/internal/space/domain"
)

// version 是服务器版本，发布时通过 -ldflags 注入。
var version = "0.1.0-dev"

const usage = `用法：
  eucli-cfd setup     [--data 目录] [--listen 127.0.0.1:47100] [--max-builds 2] [--round-delay 0]
                      初始化服务器，生成 Key；round-delay 是合并队列的凑批时间（秒）
  eucli-cfd serve     [--data 目录]   运行服务器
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

func defaultDataDir() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "eucli-code-factory", "server")
}

func dataFlag(fs *flag.FlagSet) *string {
	return fs.String("data", defaultDataDir(), "服务器数据目录")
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
	listen := fs.String("listen", "127.0.0.1:47100", "监听地址，只能是本机地址")
	maxBuilds := fs.Int("max-builds", 2, "同时运行的构建数量上限")
	roundDelay := fs.Int("round-delay", 0, "合并队列的凑批时间（秒）")
	if err := parse(fs, args); err != nil {
		return err
	}
	if err := httpapi.ValidateListen(*listen); err != nil {
		return err
	}
	if err := (job.Limits{MaxBuilds: *maxBuilds}).Validate(); err != nil {
		return err
	}
	if err := mergequeue.RoundDelay(*roundDelay).Validate(); err != nil {
		return err
	}
	data := store.NewServerData(*dir)
	if _, err := data.LoadServerConfig(); !errors.Is(err, store.ErrNoServerConfig) {
		if err != nil {
			return err
		}
		return fmt.Errorf("服务器已在 %s 初始化；需要更换 Key 时使用 eucli-cfd reset-key", *dir)
	}
	key, err := newKey()
	if err != nil {
		return err
	}
	port := listenPort(*listen)
	if err := serviceprofile.ValidatePort(port); err != nil {
		return fmt.Errorf("监听地址 %q 的端口不合法：%w", *listen, err)
	}
	if err := serviceprofile.Save(*dir, serviceprofile.Profile{Port: port, Key: key}); err != nil {
		return err
	}
	cfg := store.ServerConfig{MaxBuilds: *maxBuilds, RoundDelay: *roundDelay}
	if err := data.SaveServerConfig(cfg); err != nil {
		return err
	}
	return printJSON(map[string]string{
		"status": "ok",
		"data":   *dir,
		"server": "http://" + *listen,
		"key":    key,
		"note":   "Key 只显示这一次，请用 eucli-cf client set key 配置到客户端；服务画像见数据目录下的 service-profile.json",
	})
}

func resetKey(args []string) error {
	fs := flag.NewFlagSet("reset-key", flag.ContinueOnError)
	dir := dataFlag(fs)
	if err := parse(fs, args); err != nil {
		return err
	}
	profile, err := serviceprofile.Load(*dir)
	if err != nil {
		return err
	}
	key, err := newKey()
	if err != nil {
		return err
	}
	profile.Key = key
	if err := serviceprofile.Save(*dir, profile); err != nil {
		return err
	}
	return printJSON(map[string]string{"status": "ok", "key": key,
		"note": "旧 Key 已失效；正在运行的服务器需要重启后才使用新 Key"})
}

func serve(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	dir := dataFlag(fs)
	if err := parse(fs, args); err != nil {
		return err
	}
	logger := log.New(os.Stderr, "eucli-cfd ", log.LstdFlags)
	data := store.NewServerData(*dir)
	cfg, err := data.LoadServerConfig()
	if errors.Is(err, store.ErrNoServerConfig) {
		return fmt.Errorf("%w；请先执行 eucli-cfd setup", err)
	}
	if err != nil {
		return err
	}
	// 服务画像是端口与钥匙的唯一权威：平台按同一位置读写它，半途改动需要重启才生效。
	profile, err := serviceprofile.Load(*dir)
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("找不到服务画像 %s：请先执行 eucli-cfd setup", serviceprofile.Path(*dir))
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
	tester := instanceapp.NewTester(steps, seedapp.NewPreparer(store.Seeds{}))
	seeds := seedapp.New(seedapp.Deps{
		Spaces: spaces, Manifests: runner, Git: gitClient, Store: store.Seeds{}, Steps: steps, Now: time.Now,
	})
	branches := branchapp.New(branchapp.Deps{
		Spaces: spaces, Registries: files, Git: gitClient, Adapter: runner,
		Tester:      tester,
		Dirs:        dirs,
		RetireGuard: mergequeueapp.RetireGuard{Spaces: spaces, Queues: files},
		Now:         time.Now, DepsTimeout: timeouts.Deps,
	})
	queue := mergequeueapp.New(mergequeueapp.Deps{
		Spaces: spaces, Queues: files, Git: queueGit{gitClient}, Branches: branches,
		Manifests: runner, Tester: tester, Seeds: seeds, Now: time.Now,
	})
	scheduler := mergequeueapp.NewScheduler(queue, roundJobs{jobs}, roundDelay.Duration(), logger.Printf)
	defer scheduler.Close()
	handler, err := httpapi.New(httpapi.Deps{Spaces: spaces, Branches: branches, Queue: queue, Scheduler: scheduler,
		Seeds: seeds, Jobs: jobs}, version, fmt.Sprintf("%s（%s）", gitClient.Path(), gitClient.Version())).Handler(httpapi.HashKey(profile.Key))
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
	logger.Printf("版本 %s，监听 %s，数据目录 %s，git %s %s，凑批时间 %d 秒", version, listen, *dir,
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
