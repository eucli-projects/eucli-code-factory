package console

import (
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// lockedBuffer 是可并发读写的缓冲区。
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// startServe 启动 Serve 并返回监听地址、就绪输出与拨号用的 URL。
func startServe(t *testing.T) (ready *lockedBuffer, wsURL string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ready = &lockedBuffer{}
	s := newTestService(t)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := Serve(ln, "tk", s, ready); err != nil && !isClosedErr(err) {
			t.Errorf("Serve 意外失败：%v", err)
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		<-done
	})
	return ready, "ws://" + ln.Addr().String()
}

// isClosedErr 判断是否是监听被关闭导致的错误。
func isClosedErr(err error) bool {
	return errors.Is(err, http.ErrServerClosed) || strings.Contains(err.Error(), "use of closed network connection")
}

// dial 用令牌连接并返回连接。
func dial(t *testing.T, wsURL string) *websocket.Conn {
	t.Helper()
	conn, resp, err := websocket.DefaultDialer.Dial(wsURL+"?token=tk", nil)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		t.Fatalf("拨号失败：%v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// send 发送一个请求帧。
func send(t *testing.T, conn *websocket.Conn, frame string) {
	t.Helper()
	if err := conn.WriteMessage(websocket.TextMessage, []byte(frame)); err != nil {
		t.Fatalf("写请求失败：%v", err)
	}
}

// readFrame 读一帧并用 5 秒超时保护。
func readFrame(t *testing.T, conn *websocket.Conn) map[string]any {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	_, data, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("读响应失败：%v", err)
	}
	var frame map[string]any
	if err := json.Unmarshal(data, &frame); err != nil {
		t.Fatalf("响应不是 JSON：%s", data)
	}
	return frame
}

func TestServeWritesReadyLine(t *testing.T) {
	ready, _ := startServe(t)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && !strings.Contains(ready.String(), "\n") {
		time.Sleep(10 * time.Millisecond)
	}
	line := ready.String()
	if strings.Count(line, "\n") != 1 || !strings.HasSuffix(line, "\n") {
		t.Fatalf("就绪信息应恰好一行并以换行结尾：%q", line)
	}
	var got struct {
		Type string `json:"type"`
		IPC  struct {
			Mode            string `json:"mode"`
			Transport       string `json:"transport"`
			URL             string `json:"url"`
			ProtocolVersion int    `json:"protocolVersion"`
		} `json:"ipc"`
	}
	if err := json.Unmarshal([]byte(line), &got); err != nil {
		t.Fatalf("就绪信息不是 JSON：%s", line)
	}
	if got.Type != "ready" || got.IPC.Mode != "direct" || got.IPC.Transport != "local-websocket" ||
		got.IPC.ProtocolVersion != 1 || !regexp.MustCompile(`^ws://127\.0\.0\.1:\d+$`).MatchString(got.IPC.URL) {
		t.Fatalf("就绪信息不对：%s", line)
	}
}

func TestServeRejectsMissingToken(t *testing.T) {
	_, wsURL := startServe(t)
	conn, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err == nil {
		_ = conn.Close()
		t.Fatal("不带令牌不应连上")
	}
	if resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("不带令牌应返回 401：%v", resp)
	}
	_ = resp.Body.Close()
}

func TestServeUnknownMethod(t *testing.T) {
	_, wsURL := startServe(t)
	conn := dial(t, wsURL)
	send(t, conn, `{"id":"1","type":"request","method":"nope","params":{}}`)
	frame := readFrame(t, conn)
	if frame["id"] != "1" || frame["ok"] != false {
		t.Fatalf("响应不对：%v", frame)
	}
	frameErr, _ := frame["error"].(map[string]any)
	if frameErr["code"] != "unknown-method" {
		t.Fatalf("错误码应为 unknown-method：%v", frame)
	}
}

func TestServeConnectionGet(t *testing.T) {
	_, wsURL := startServe(t)
	conn := dial(t, wsURL)
	send(t, conn, `{"id":"1","type":"request","method":"connection.get"}`)
	frame := readFrame(t, conn)
	result, _ := frame["result"].(map[string]any)
	if frame["ok"] != true || result["configured"] != false {
		t.Fatalf("未配置时 connection.get 应返回 configured:false：%v", frame)
	}
}

func TestServeConcurrentRequests(t *testing.T) {
	_, wsURL := startServe(t)
	conn := dial(t, wsURL)
	send(t, conn, `{"id":"a","type":"request","method":"connection.get"}`)
	send(t, conn, `{"id":"b","type":"request","method":"connection.get"}`)
	ids := map[string]bool{}
	for i := 0; i < 2; i++ {
		id, _ := readFrame(t, conn)["id"].(string)
		ids[id] = true
	}
	if !ids["a"] || !ids["b"] {
		t.Fatalf("两个请求都应收到响应：%v", ids)
	}
}

func TestServeIgnoresOtherFrameTypes(t *testing.T) {
	_, wsURL := startServe(t)
	conn := dial(t, wsURL)
	send(t, conn, `{"id":"x","type":"ping"}`)
	send(t, conn, `{"id":"1","type":"request","method":"connection.get"}`)
	if frame := readFrame(t, conn); frame["id"] != "1" {
		t.Fatalf("只应收到正常请求的响应：%v", frame)
	}
}
