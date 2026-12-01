// Package portprobe 探测本机端口是否空闲。
package portprobe

import (
	"net"
	"strconv"
)

// Free 报告端口当前是否空闲：能在本机回环地址上监听即视为空闲，探测后立即释放。
// 只探测回环地址，避免在全部网卡上监听触发防火墙提示。
func Free(port int) bool {
	l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return false
	}
	_ = l.Close()
	return true
}
