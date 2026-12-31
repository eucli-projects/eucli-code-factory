package fsview

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenFileStreamsRegularAndBlocksTraversal(t *testing.T) {
	root := t.TempDir()
	imgPath := filepath.Join(root, "assets", "sample.png")
	if err := os.MkdirAll(filepath.Dir(imgPath), 0o755); err != nil {
		t.Fatal(err)
	}
	payload := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x01, 0x02, 0x03}
	if err := os.WriteFile(imgPath, payload, 0o644); err != nil {
		t.Fatal(err)
	}

	r := NewReader()
	raw, err := r.OpenFile(context.Background(), root, "assets/sample.png")
	if err != nil {
		t.Fatalf("OpenFile failed: %v", err)
	}
	defer func() { _ = raw.Reader.Close() }()

	if raw.ContentType != "image/png" || raw.Size != int64(len(payload)) || raw.Name != "sample.png" {
		t.Fatalf("unexpected raw metadata: %+v", raw)
	}
	if _, err := raw.Reader.Seek(4, io.SeekStart); err != nil {
		t.Fatalf("seek failed: %v", err)
	}
	tail, err := io.ReadAll(raw.Reader)
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}
	if string(tail) != string(payload[4:]) {
		t.Fatalf("seeked bytes mismatch: got %x want %x", tail, payload[4:])
	}

	if _, err := r.OpenFile(context.Background(), root, "../escape.png"); err == nil {
		t.Fatal("expected path traversal rejection")
	}
	if _, err := r.OpenFile(context.Background(), root, "assets"); err == nil || !strings.Contains(err.Error(), "目录") {
		t.Fatalf("expected directory rejection, got: %v", err)
	}
	if _, err := r.OpenFile(context.Background(), root, "assets/missing.png"); !os.IsNotExist(err) {
		t.Fatalf("expected os.ErrNotExist for missing file, got: %v", err)
	}
}
