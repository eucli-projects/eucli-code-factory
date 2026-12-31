package console

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"eucli-repodesk/internal/api"
	"eucli-repodesk/internal/infra/rddclient"
)

// OpenFolderResult 是 spaces.openFolder 的返回结构。
type OpenFolderResult struct {
	OK   bool   `json:"ok"`
	Path string `json:"path"`
}

// SetFolderOpener 替换本机打开目录的执行器（测试或受控验证时注入，未设置时默认调用系统文件管理器）。
func (s *Service) SetFolderOpener(fn func(string) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.openDir = fn
}

func (s *Service) folderOpener() func(string) error {
	s.mu.Lock()
	fn := s.openDir
	s.mu.Unlock()
	if fn != nil {
		return fn
	}
	return openDirectoryInOS
}

// openFolderMethods 仅允许打开已在 eucli-rdd 登记且真实存在于本机磁盘的目录，拒绝任意裸路径传入。
var openFolderMethods = map[string]handler{
	"spaces.openFolder": func(ctx context.Context, s *Service, raw json.RawMessage) (any, error) {
		p, err := decode[spaceParams](raw)
		if err != nil {
			return nil, err
		}
		if err := required("space", p.Space); err != nil {
			return nil, err
		}
		c, server, err := s.connected(ctx)
		if err != nil {
			return nil, err
		}
		resp, err := c.ListSpacesWithResponse(ctx)
		if err != nil {
			return nil, rddclient.Unreachable(server, err)
		}
		list, err := rddclient.Expect(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
		if err != nil {
			return nil, err
		}
		root, ok := findSpaceRoot(list, p.Space)
		if !ok {
			return nil, &paramsError{msg: fmt.Sprintf("找不到已登记的仓库或目录：%s", p.Space)}
		}
		cleanPath, err := validateLocalDir(root)
		if err != nil {
			return nil, err
		}
		if err := s.folderOpener()(cleanPath); err != nil {
			return nil, fmt.Errorf("打开文件夹失败：%w", err)
		}
		return OpenFolderResult{OK: true, Path: cleanPath}, nil
	},
}

func findSpaceRoot(list *[]api.Registration, spaceID string) (string, bool) {
	if list == nil {
		return "", false
	}
	for _, item := range *list {
		if item.Id == spaceID {
			return item.Root, true
		}
	}
	return "", false
}

func validateLocalDir(root string) (string, error) {
	trimmed := strings.TrimSpace(root)
	if trimmed == "" {
		return "", &paramsError{msg: "仓库根目录路径为空"}
	}
	cleanPath := filepath.Clean(trimmed)
	info, err := os.Stat(cleanPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("本机找不到目录 %s（可能已被移动、删除，或当前连接的是远程服务器）", cleanPath)
		}
		return "", fmt.Errorf("无法访问目录 %s：%w", cleanPath, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("路径 %s 不是有效目录", cleanPath)
	}
	return cleanPath, nil
}

func openDirectoryInOS(dir string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer.exe", dir)
	case "darwin":
		cmd = exec.Command("open", dir)
	default:
		cmd = exec.Command("xdg-open", dir)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		_ = cmd.Wait()
	}()
	return nil
}
