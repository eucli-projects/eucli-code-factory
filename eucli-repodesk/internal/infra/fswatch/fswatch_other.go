//go:build !windows

package fswatch

func watch(string, func(), func(error)) (Watcher, error) { return nil, ErrUnsupported }
