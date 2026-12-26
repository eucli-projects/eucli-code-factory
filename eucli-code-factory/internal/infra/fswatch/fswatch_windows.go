//go:build windows

package fswatch

import (
	"errors"
	"fmt"
	"sync"

	"golang.org/x/sys/windows"
)

// bufferSize 是一次接收变化通知的缓冲区大小。溢出时系统返回零长度结果，照样视为一次变化。
const bufferSize = 64 * 1024

const notifyMask = windows.FILE_NOTIFY_CHANGE_FILE_NAME | windows.FILE_NOTIFY_CHANGE_DIR_NAME |
	windows.FILE_NOTIFY_CHANGE_SIZE | windows.FILE_NOTIFY_CHANGE_LAST_WRITE

// winWatcher 用 ReadDirectoryChangesW 的重叠 I/O 递归监听；stop 事件用于唤醒并结束等待。
type winWatcher struct {
	dir  windows.Handle
	stop windows.Handle
	done chan struct{}
	once sync.Once
}

func watch(dir string, onChange func(), onFail func(error)) (Watcher, error) {
	path, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return nil, fmt.Errorf("监听路径 %q 不合法：%w", dir, err)
	}
	h, err := windows.CreateFile(path, windows.FILE_LIST_DIRECTORY,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return nil, fmt.Errorf("打开监听目录 %s 失败：%w", dir, err)
	}
	stop, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		_ = windows.CloseHandle(h)
		return nil, fmt.Errorf("创建监听停止事件失败：%w", err)
	}
	ready, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		_ = windows.CloseHandle(h)
		_ = windows.CloseHandle(stop)
		return nil, fmt.Errorf("创建监听事件失败：%w", err)
	}
	armed := make(chan error, 1)
	w := &winWatcher{dir: h, stop: stop, done: make(chan struct{})}
	go func() {
		defer close(w.done)
		defer func() { _ = windows.CloseHandle(h) }()
		defer func() { _ = windows.CloseHandle(stop) }()
		defer func() { _ = windows.CloseHandle(ready) }()
		buf := make([]byte, bufferSize)
		ov := windows.Overlapped{HEvent: ready}
		if err := windows.ReadDirectoryChanges(w.dir, &buf[0], uint32(len(buf)), true, notifyMask, nil, &ov, 0); err != nil {
			armed <- err
			return
		}
		armed <- nil
		if err := w.loop(ready, buf, &ov, onChange); err != nil {
			onFail(fmt.Errorf("监听 %s 中止：%w", dir, err))
		}
	}()
	if err := <-armed; err != nil {
		<-w.done
		return nil, fmt.Errorf("启动监听 %s 失败：%w", dir, err)
	}
	return w, nil
}

// loop 等待已挂起的 ReadDirectoryChanges 完成并续挂下一轮；收到停止信号时返回 nil，出错时返回错误。
func (w *winWatcher) loop(ready windows.Handle, buf []byte, ov *windows.Overlapped, onChange func()) error {
	for {
		which, err := windows.WaitForMultipleObjects([]windows.Handle{ready, w.stop}, false, windows.INFINITE)
		if err != nil {
			return err
		}
		if which == windows.WAIT_OBJECT_0+1 {
			_ = windows.CancelIoEx(w.dir, ov)
			var n uint32
			_ = windows.GetOverlappedResult(w.dir, ov, &n, true)
			return nil
		}
		var n uint32
		if err := windows.GetOverlappedResult(w.dir, ov, &n, false); err != nil &&
			!errors.Is(err, windows.ERROR_NOTIFY_ENUM_DIR) {
			return err
		}
		if err := windows.ResetEvent(ready); err != nil {
			return err
		}
		onChange()
		*ov = windows.Overlapped{HEvent: ready}
		if err := windows.ReadDirectoryChanges(w.dir, &buf[0], uint32(len(buf)), true, notifyMask, nil, ov, 0); err != nil {
			return err
		}
	}
}

func (w *winWatcher) Close() error {
	w.once.Do(func() { _ = windows.SetEvent(w.stop) })
	<-w.done
	return nil
}
