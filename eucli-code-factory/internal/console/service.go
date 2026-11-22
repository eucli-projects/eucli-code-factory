package console

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"eucli-code-factory/internal/api"
	"eucli-code-factory/internal/infra/cfdclient"
)

// Service 持有当前连接，并把界面的请求转交服务器。
type Service struct {
	file    *ConnectionFile
	timeout time.Duration
	mu      sync.Mutex
	conn    Connection
	client  *api.ClientWithResponses // 与 conn 对应；为 nil 表示尚未建立
	loaded  bool                     // 是否已从文件读取过
}

// NewService 创建后台服务。
func NewService(file *ConnectionFile, timeout time.Duration) *Service {
	return &Service{file: file, timeout: timeout}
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

// current 取当前连接，返回是否已配置。
func (s *Service) current() (Connection, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return Connection{}, false, err
	}
	return s.conn, s.conn.Server != "", nil
}

// connected 取客户端与服务器地址；未配置时返回 errNotConfigured。
// 读连接与建客户端在同一次加锁内完成，避免与 save 交错时缓存旧连接的客户端。
func (s *Service) connected() (*api.ClientWithResponses, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return nil, "", err
	}
	if s.conn.Server == "" {
		return nil, "", errNotConfigured
	}
	if s.client == nil {
		c, err := cfdclient.New(s.conn.Server, s.conn.Key, s.timeout)
		if err != nil {
			return nil, "", err
		}
		s.client = c
	}
	return s.client, s.conn.Server, nil
}

// loadLocked 首次使用时从文件读取连接；调用方必须持有 s.mu。
func (s *Service) loadLocked() error {
	if s.loaded {
		return nil
	}
	conn, _, err := s.file.Load()
	if err != nil {
		return err
	}
	s.conn, s.loaded = conn, true
	return nil
}

// save 保存连接并让缓存的客户端失效。
func (s *Service) save(c Connection) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.file.Save(c); err != nil {
		return err
	}
	s.conn, s.client, s.loaded = c, nil, true
	return nil
}
