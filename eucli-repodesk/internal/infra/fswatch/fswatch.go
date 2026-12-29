// Package fswatch 监听目录树的变化：只报告“有变化”，不报告具体是哪个文件。
//
// 调用方据此重新计算，因此丢失细节（如系统缓冲区溢出）不影响正确性，统一报告一次变化即可。
package fswatch

import "errors"

// ErrUnsupported 表示当前平台不支持目录监听。
var ErrUnsupported = errors.New("当前平台不支持目录监听")

// Watcher 是一个正在运行的目录监听。
type Watcher interface {
	// Close 停止监听并等待内部 goroutine 退出；可重复调用。
	Close() error
}

// Watch 递归监听 dir：目录树中有文件或子目录被创建、删除、改名、写入时调用 onChange；
// 监听因错误中止（如目录被删除）时调用一次 onFail，此后不再有任何回调。
// 两个回调都在内部 goroutine 中调用，必须很快返回，且不得在回调中同步调用 Close。
func Watch(dir string, onChange func(), onFail func(error)) (Watcher, error) {
	return watch(dir, onChange, onFail)
}
