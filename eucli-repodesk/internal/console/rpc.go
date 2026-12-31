package console

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"sync"

	"github.com/gorilla/websocket"
)

// protocolVersion 是本机 websocket 帧协议的版本，与模范应用一致。
const protocolVersion = 1

// requestFrame 是界面发来的请求帧。
type requestFrame struct {
	ID     string          `json:"id"`
	Type   string          `json:"type"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

// responseFrame 是回给界面的响应帧。
type responseFrame struct {
	ID     string      `json:"id"`
	Type   string      `json:"type"`
	OK     bool        `json:"ok"`
	Result any         `json:"result,omitempty"`
	Error  *frameError `json:"error,omitempty"`
}

// frameError 说明失败原因，code 供界面区分处理。
type frameError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// readyLine 是写到标准输出的就绪信息。
type readyLine struct {
	Type string   `json:"type"`
	IPC  readyIPC `json:"ipc"`
}

// readyIPC 描述本机通信方式与地址。
type readyIPC struct {
	Mode            string `json:"mode"`
	Transport       string `json:"transport"`
	URL             string `json:"url"`
	ProtocolVersion int    `json:"protocolVersion"`
}

// upgrader 把 HTTP 连接升级为 websocket。令牌已把关，因此接受任何来源，与模范应用相同。
var upgrader = websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}

// Serve 先向 ready 写一行就绪信息，再在 ln 上提供 websocket 服务，直到 ln 被关闭。
func Serve(ln net.Listener, token string, s *Service, ready io.Writer) error {
	line := readyLine{Type: "ready", IPC: readyIPC{
		Mode: "direct", Transport: "local-websocket",
		URL: "ws://" + ln.Addr().String(), ProtocolVersion: protocolVersion,
	}}
	data, err := json.Marshal(line)
	if err != nil {
		return fmt.Errorf("编码就绪信息失败：%w", err)
	}
	if _, err := ready.Write(append(data, '\n')); err != nil {
		return fmt.Errorf("输出就绪信息失败：%w", err)
	}
	srv := &http.Server{Handler: handlerWithToken(token, s)}
	return srv.Serve(ln)
}

// handlerWithToken 校验令牌并按路径分流：/media 走 HTTP Range 流式代理，其余升级为 websocket RPC。
func handlerWithToken(token string, s *Service) http.Handler {
	want := []byte(token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := []byte(r.URL.Query().Get("token"))
		if subtle.ConstantTimeCompare(got, want) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/media" {
			s.serveMedia(w, r)
			return
		}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("升级 websocket 失败：%v", err)
			return
		}
		serveConn(conn, s)
	})
}

// serveConn 为一个连接服务，直到读失败。同一连接的写操作用互斥量保护。
func serveConn(conn *websocket.Conn, s *Service) {
	var writeMu sync.Mutex
	defer func() { _ = conn.Close() }()
	for {
		var req requestFrame
		if err := conn.ReadJSON(&req); err != nil {
			return
		}
		if req.ID == "" || req.Type != "request" {
			continue
		}
		go func(req requestFrame) {
			result, err := s.Call(context.Background(), req.Method, req.Params)
			frame := responseFrame{ID: req.ID, Type: "response", OK: err == nil, Result: result}
			if err != nil {
				frame.Error = &frameError{Code: ErrorCode(err), Message: err.Error()}
			}
			writeMu.Lock()
			defer writeMu.Unlock()
			if err := conn.WriteJSON(frame); err != nil {
				log.Printf("写响应失败：%v", err)
			}
		}(req)
	}
}
