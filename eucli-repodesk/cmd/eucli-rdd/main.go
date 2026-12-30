// eucli-rdd 是 eucli-repodesk 的独立 HTTP 服务器：多分支仓库登记与只读 Git 查看服务。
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
	"syscall"
	"time"

	"eucli-repodesk/internal/api"
	fileviewapp "eucli-repodesk/internal/fileview/app"
	fileview "eucli-repodesk/internal/fileview/domain"
	gitviewapp "eucli-repodesk/internal/gitview/app"
	gitview "eucli-repodesk/internal/gitview/domain"
	"eucli-repodesk/internal/infra/datadir"
	"eucli-repodesk/internal/infra/fsview"
	"eucli-repodesk/internal/infra/fswatch"
	"eucli-repodesk/internal/infra/git"
	"eucli-repodesk/internal/infra/gitsidecar"
	"eucli-repodesk/internal/infra/httpapi"
	"eucli-repodesk/internal/infra/serviceprofile"
	"eucli-repodesk/internal/infra/store"
	spaceapp "eucli-repodesk/internal/space/app"
	space "eucli-repodesk/internal/space/domain"
)

// version 是服务器版本，发布时通过 -ldflags 注入。
var version = "0.1.0-dev"

const gracefulShutdownTimeout = 10 * time.Second

const usage = `用法：
  eucli-rdd setup     [--data 目录] [--listen 127.0.0.1:9371]
                      初始化服务器，生成 Key；数据目录默认是程序目录下的 data
  eucli-rdd serve     [--data 目录] [--listen 127.0.0.1:PORT] [--watch-stdin]
                      运行服务器；尚未初始化时自动初始化并显示一次 Key
  eucli-rdd reset-key [--data 目录]   重新生成 Key
  eucli-rdd version`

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

func writeReadyLine(w io.Writer, listen string) error {
	payload, err := json.Marshal(struct {
		Type       string `json:"type"`
		Server     string `json:"server"`
		Listen     string `json:"listen"`
		Version    string `json:"version"`
		APIVersion string `json:"apiVersion"`
	}{
		Type:       "ready",
		Server:     "http://" + listen,
		Listen:     listen,
		Version:    version,
		APIVersion: api.APIVersion,
	})
	if err != nil {
		return err
	}
	_, err = w.Write(append(payload, '\n'))
	return err
}

func dataFlag(fs *flag.FlagSet) *string {
	return fs.String("data", "", "服务器数据目录；留空时取程序目录下的 data")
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

func serve(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	dir := dataFlag(fs)
	listenOverride := fs.String("listen", "", "临时覆写监听地址（本机地址，允许端口 0，用于宿主托管启动）")
	watchStdin := fs.Bool("watch-stdin", false, "标准输入关闭时自动优雅退出（供宿主进程托管使用）")
	if err := parse(fs, args); err != nil {
		return err
	}
	logger := log.New(os.Stderr, "eucli-rdd ", log.LstdFlags)
	resolved, err := datadir.Resolve(*dir)
	if err != nil {
		return err
	}
	if !store.NewServerData(resolved).Initialized() {
		created, err := initialize(resolved, initialization{Listen: defaultListen})
		if err != nil {
			return fmt.Errorf("首次启动自动初始化失败：%w", err)
		}
		logger.Printf("首次启动已完成初始化，Key %s（仅显示这一次；可用 eucli-rdd reset-key 更换）", created.Key)
	}
	data := store.NewServerData(resolved)
	if err := data.Migrate(); err != nil {
		return err
	}
	if _, err := data.LoadServerConfig(); errors.Is(err, store.ErrNoServerConfig) {
		return fmt.Errorf("%w；请先执行 eucli-rdd setup", err)
	} else if err != nil {
		return err
	}
	profile, err := serviceprofile.Load(resolved)
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("找不到服务画像 %s：请先执行 eucli-rdd setup", serviceprofile.Path(resolved))
	}
	if err != nil {
		return err
	}
	listen := fmt.Sprintf("127.0.0.1:%d", profile.Port)
	if *listenOverride != "" {
		listen = *listenOverride
	}
	if err := httpapi.ValidateListen(listen); err != nil {
		return err
	}

	ctx := context.Background()
	gitReader := git.NewReader()
	spaces := spaceapp.New(spaceapp.Deps{
		Discoverer: gitReader,
		Git:        gitReader,
		Directory:  data,
		NewID:      newSpaceID,
		Canonical:  store.Canonical,
		ModTime:    dirModTimeMillis,
	})
	sidecarPath, err := gitsidecar.Locate()
	if err != nil {
		return err
	}
	sidecar := gitsidecar.New(sidecarPath, log.New(os.Stderr, "eucli-rdd-gitview ", log.LstdFlags))
	defer func() {
		if err := sidecar.Close(); err != nil {
			logger.Printf("关闭 Git 视图子进程失败：%v", err)
		}
	}()
	gitViews := gitviewapp.New(gitviewapp.Deps{
		Targets:      spaceTargetsAdapter{spaces},
		Reader:       gitsidecar.Reader{Client: sidecar},
		Watch:        watchDir,
		Debounce:     300 * time.Millisecond,
		PollWait:     25 * time.Second,
		Idle:         time.Minute,
		OnWatchError: func(err error) { logger.Printf("Git 视图：%v", err) },
	})
	defer gitViews.Close()

	fileViews := fileviewapp.New(fileviewapp.Deps{
		Resolver:     spaceFileViewAdapter{spaces},
		Disk:         fsview.NewReader(),
		Git:          gitsidecar.TreeReader{Client: sidecar},
		Watch:        watchDir,
		Debounce:     300 * time.Millisecond,
		PollWait:     25 * time.Second,
		Idle:         15 * time.Second,
		OnWatchError: func(err error) { logger.Printf("文件视图监听：%v", err) },
	})
	defer fileViews.Close()

	handler, err := httpapi.New(httpapi.Deps{
		Spaces:   spaces,
		GitView:  gitViews,
		FileView: fileViews,
	}, version).Handler(httpapi.HashKey(profile.Key))
	if err != nil {
		return err
	}

	ln, err := net.Listen("tcp", listen)
	if err != nil {
		return fmt.Errorf("监听 %s 失败：%w", listen, err)
	}
	actualListen := ln.Addr().String()
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- server.Serve(ln) }()

	if err := writeReadyLine(os.Stdout, actualListen); err != nil {
		logger.Printf("写出就绪信号失败：%v", err)
	}
	logger.Printf("版本 %s，监听 %s，数据目录 %s", version, actualListen, resolved)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	var stdinClosed <-chan struct{}
	if *watchStdin {
		ch := make(chan struct{})
		go func() {
			_, _ = io.Copy(io.Discard, os.Stdin)
			close(ch)
		}()
		stdinClosed = ch
	}

	select {
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("服务器停止：%w", err)
	case sig := <-stop:
		logger.Printf("收到 %s，正在停止", sig)
	case <-stdinClosed:
		logger.Printf("标准输入已关闭，正在停止")
	}
	shutdownCtx, cancel := context.WithTimeout(ctx, gracefulShutdownTimeout)
	defer cancel()
	return server.Shutdown(shutdownCtx)
}

func newSpaceID() (space.ID, error) {
	var b [space.IDBytes]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return space.NewID(b), nil
}

// spaceTargetsAdapter 把空间用例的目标列表映射为 Git 视图目标。
type spaceTargetsAdapter struct {
	spaces *spaceapp.Service
}

var _ gitviewapp.Targets = spaceTargetsAdapter{}

func (a spaceTargetsAdapter) Targets(ctx context.Context, spaceID, repoID string) ([]gitview.Target, error) {
	items, err := a.spaces.Targets(ctx, space.ID(spaceID), repoID)
	if err != nil {
		return nil, err
	}
	out := make([]gitview.Target, 0, len(items))
	for _, v := range items {
		out = append(out, gitview.Target{
			Name:       v.Name,
			Worktree:   v.Worktree,
			GitDir:     v.GitDir,
			Main:       v.Main,
			CheckedOut: v.CheckedOut,
			Detached:   v.Detached,
			Head:       v.Head,
			Problem:    v.Problem,
		})
	}
	return out, nil
}

// spaceFileViewAdapter 把目录位置与选定子仓库目标映射给文件视图。
type spaceFileViewAdapter struct {
	spaces *spaceapp.Service
}

var _ fileviewapp.TargetResolver = spaceFileViewAdapter{}

func (a spaceFileViewAdapter) ResolveSpace(ctx context.Context, spaceID, repoID string) (fileview.SpaceLocation, error) {
	resolved, err := a.spaces.FileTargets(ctx, space.ID(spaceID), repoID)
	if err != nil {
		return fileview.SpaceLocation{}, err
	}
	targets := make([]fileview.Target, 0, len(resolved.Targets))
	for _, b := range resolved.Targets {
		targets = append(targets, fileview.Target{
			Name:       b.Name,
			Worktree:   b.Worktree,
			Main:       b.Main,
			CheckedOut: b.CheckedOut,
			Head:       b.Head,
			Problem:    b.Problem,
		})
	}
	return fileview.SpaceLocation{
		Root:     resolved.Root,
		RepoID:   resolved.RepoID,
		RepoRoot: resolved.RepoRoot,
		Targets:  targets,
	}, nil
}

func watchDir(dir string, onChange func(), onFail func(error)) (io.Closer, error) {
	return fswatch.Watch(dir, onChange, onFail)
}

func dirModTimeMillis(dir string) (int64, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return 0, err
	}
	return info.ModTime().UnixMilli(), nil
}
