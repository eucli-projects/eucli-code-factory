// Package app 实现全局端口分配的用例：为分支确保端口、释放端口与查询端口。
// 全部开发空间共用同一张分配表，所有修改在服务内依次执行。
package app

import (
	"sync"

	port "eucli-code-factory/internal/port/domain"
)

// Store 读写全局端口分配表。
type Store interface {
	LoadPorts() (*port.Table, error)
	SavePorts(t *port.Table) error
}

// Deps 汇集端口用例依赖的外部能力。
type Deps struct {
	Store Store
	Range port.Range
	// Free 探测端口当前是否空闲（没有进程占用）。
	Free func(p int) bool
}

// Service 实现端口用例。
type Service struct {
	d  Deps
	mu sync.Mutex
}

// New 创建端口服务。
func New(d Deps) *Service { return &Service{d: d} }

// Ensure 让分支恰好拥有 names 这些端口：保留仍空闲的已有端口，换掉被占用的，补齐缺少的，释放不再使用的。
// 返回分支最终的端口（端口名 → 端口）。
func (s *Service) Ensure(space, branch string, names []string) (map[string]int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.d.Store.LoadPorts()
	if err != nil {
		return nil, err
	}
	owner := port.Owner{Space: space, Branch: branch}
	before := t.Of(owner)
	got, err := t.Ensure(owner, names, s.d.Range, s.d.Free)
	if err != nil {
		return nil, err
	}
	if !changed(before, got) {
		return got, nil
	}
	if err := s.d.Store.SavePorts(t); err != nil {
		return nil, err
	}
	return got, nil
}

// Release 释放分支名下的全部端口，返回被释放的端口。
func (s *Service) Release(space, branch string) (map[string]int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.d.Store.LoadPorts()
	if err != nil {
		return nil, err
	}
	released := t.Release(port.Owner{Space: space, Branch: branch})
	if len(released) == 0 {
		return released, nil
	}
	if err := s.d.Store.SavePorts(t); err != nil {
		return nil, err
	}
	return released, nil
}

// Of 返回分支名下的端口。
func (s *Service) Of(space, branch string) (map[string]int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.d.Store.LoadPorts()
	if err != nil {
		return nil, err
	}
	return t.Of(port.Owner{Space: space, Branch: branch}), nil
}

// OfSpace 返回开发空间名下全部分支的端口：分支名 → 端口名 → 端口。
func (s *Service) OfSpace(space string) (map[string]map[string]int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.d.Store.LoadPorts()
	if err != nil {
		return nil, err
	}
	return t.OfSpace(space), nil
}

func changed(before, after map[string]int) bool {
	if len(before) != len(after) {
		return true
	}
	for k, v := range before {
		if after[k] != v {
			return true
		}
	}
	return false
}
