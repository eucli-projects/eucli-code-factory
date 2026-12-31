package console

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"eucli-repodesk/internal/api"
	"eucli-repodesk/internal/infra/rddclient"
)

// Service 持有当前连接（内置或外部服务器），并把界面的请求转交 eucli-rdd。
type Service struct {
	file    *ConnectionFile
	timeout time.Duration
	builtin BuiltinServer

	mu           sync.Mutex
	appearanceMu sync.Mutex
	prefsMu      sync.Mutex
	openDir      func(string) error
	conn         Connection
	hasFile      bool
	loaded       bool
	client       *api.ClientWithResponses
	clientURL    string
	clientKey    string
}

func (s *Service) dataDir() string {
	if s.file == nil {
		return ""
	}
	return s.file.Dir()
}

// NewService 创建只连外部服务器的后台服务（无内置服务器）。
func NewService(file *ConnectionFile, timeout time.Duration) *Service {
	return NewServiceWithBuiltin(file, timeout, nil)
}

// NewServiceWithBuiltin 创建可托管内置服务器并支持切换外部服务器的后台服务。
func NewServiceWithBuiltin(file *ConnectionFile, timeout time.Duration, builtin BuiltinServer) *Service {
	return &Service{file: file, timeout: timeout, builtin: builtin}
}

// Close 停止后台持有的内置服务器进程（若有）。
func (s *Service) Close() error {
	if s.builtin == nil {
		return nil
	}
	return s.builtin.Stop()
}

// Call 执行一个方法。处理过程中的 panic 转为内部错误。
func (s *Service) Call(ctx context.Context, method string, params json.RawMessage) (result any, err error) {
	defer func() {
		if r := recover(); r != nil {
			result, err = nil, fmt.Errorf("处理请求时发生内部错误：%v", r)
		}
	}()
	h, ok := methods[method]
	if !ok {
		return nil, &unknownMethodError{method: method}
	}
	return h(ctx, s, params)
}

func (s *Service) builtinAvailable() bool {
	return s.builtin != nil && s.builtin.Available()
}

// activeMode 返回当前有效连接模式：有配置文件时按文件决定，否则有内置服务器时默认 builtin。
func (s *Service) activeModeLocked() ConnectionMode {
	if s.hasFile {
		return s.conn.Mode
	}
	if s.builtinAvailable() {
		return ModeBuiltin
	}
	return ModeExternal
}

// view 返回给界面展示的连接状态；若处于内置模式会确保内置服务器已就绪以便展示当前地址与打码 Key。
func (s *Service) view(ctx context.Context) (ConnectionView, error) {
	s.mu.Lock()
	if err := s.loadLocked(); err != nil {
		s.mu.Unlock()
		return ConnectionView{}, err
	}
	mode := s.activeModeLocked()
	saved := s.conn
	avail := s.builtinAvailable()
	s.mu.Unlock()

	if mode == ModeBuiltin {
		if !avail {
			return ConnectionView{
				Mode:              ModeBuiltin,
				Configured:        false,
				BuiltinAvailable:  false,
				ExternalServer:    saved.Server,
				ExternalKeyMasked: rddclient.MaskKey(saved.Key),
			}, nil
		}
		active, err := s.builtin.EnsureRunning(ctx)
		if err != nil {
			return ConnectionView{}, err
		}
		return ConnectionView{
			Mode:              ModeBuiltin,
			Configured:        true,
			BuiltinAvailable:  true,
			Server:            active.Server,
			KeyMasked:         rddclient.MaskKey(active.Key),
			ExternalServer:    saved.Server,
			ExternalKeyMasked: rddclient.MaskKey(saved.Key),
		}, nil
	}

	configured := saved.Server != "" && saved.Key != ""
	return ConnectionView{
		Mode:              ModeExternal,
		Configured:        configured,
		BuiltinAvailable:  avail,
		Server:            saved.Server,
		KeyMasked:         rddclient.MaskKey(saved.Key),
		ExternalServer:    saved.Server,
		ExternalKeyMasked: rddclient.MaskKey(saved.Key),
	}, nil
}

// current 取已保存的连接配置。
func (s *Service) current() (Connection, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return Connection{}, false, err
	}
	return s.conn, s.hasFile, nil
}

// connectionTarget 返回当前生效的目标服务器地址与 API Key；未配置时返回 errNotConfigured。
func (s *Service) connectionTarget(ctx context.Context) (string, string, error) {
	s.mu.Lock()
	if err := s.loadLocked(); err != nil {
		s.mu.Unlock()
		return "", "", err
	}
	mode := s.activeModeLocked()
	saved := s.conn
	avail := s.builtinAvailable()
	s.mu.Unlock()

	if mode == ModeBuiltin {
		if !avail {
			return "", "", errNotConfigured
		}
		active, err := s.builtin.EnsureRunning(ctx)
		if err != nil {
			return "", "", err
		}
		return active.Server, active.Key, nil
	}
	if saved.Server == "" || saved.Key == "" {
		return "", "", errNotConfigured
	}
	return saved.Server, saved.Key, nil
}

// connected 取客户端与目标服务器地址；未配置时返回 errNotConfigured。
func (s *Service) connected(ctx context.Context) (*api.ClientWithResponses, string, error) {
	targetServer, targetKey, err := s.connectionTarget(ctx)
	if err != nil {
		return nil, "", err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client != nil && s.clientURL == targetServer && s.clientKey == targetKey {
		return s.client, targetServer, nil
	}
	c, err := rddclient.New(targetServer, targetKey, s.timeout)
	if err != nil {
		return nil, "", err
	}
	s.client, s.clientURL, s.clientKey = c, targetServer, targetKey
	return c, targetServer, nil
}

func (s *Service) loadLocked() error {
	if s.loaded {
		return nil
	}
	conn, exists, err := s.file.Load()
	if err != nil {
		return err
	}
	s.conn, s.hasFile, s.loaded = conn, exists, true
	return nil
}

// save 保存连接并让缓存的客户端失效；切到外部模式时停止内置服务器。
func (s *Service) save(c Connection) error {
	s.mu.Lock()
	if err := s.file.Save(c); err != nil {
		s.mu.Unlock()
		return err
	}
	s.conn, s.hasFile, s.loaded = c, true, true
	s.client, s.clientURL, s.clientKey = nil, "", ""
	s.mu.Unlock()

	if c.Mode == ModeExternal && s.builtin != nil {
		_ = s.builtin.Stop()
	}
	return nil
}
