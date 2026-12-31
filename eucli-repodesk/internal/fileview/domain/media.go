package domain

import (
	"io"
	"path"
	"strings"
	"time"
)

// MediaKind 区分受支持的内联媒体预览类别。
type MediaKind string

const (
	MediaNone  MediaKind = ""
	MediaImage MediaKind = "image"
	MediaVideo MediaKind = "video"
)

// MaxGitRawBlobBytes 是未检出分支 Git 对象原始流读取的上限（32 MiB）；
// 磁盘实时文件走原生文件句柄流式读取，不受此上限约束。
const MaxGitRawBlobBytes int64 = 32 * 1024 * 1024

// RawFile 表示可按字节 Range 流式传输的只读文件句柄与元信息。
type RawFile struct {
	Reader      io.ReadSeekCloser
	Name        string
	Size        int64
	ModTime     time.Time
	ContentType string
}

type mediaSpec struct {
	mime string
	kind MediaKind
}

var mediaSpecByExt = map[string]mediaSpec{
	".png":  {mime: "image/png", kind: MediaImage},
	".jpg":  {mime: "image/jpeg", kind: MediaImage},
	".jpeg": {mime: "image/jpeg", kind: MediaImage},
	".webp": {mime: "image/webp", kind: MediaImage},
	".gif":  {mime: "image/gif", kind: MediaImage},
	".bmp":  {mime: "image/bmp", kind: MediaImage},
	".ico":  {mime: "image/x-icon", kind: MediaImage},
	".avif": {mime: "image/avif", kind: MediaImage},
	".svg":  {mime: "image/svg+xml", kind: MediaImage},
	".mp4":  {mime: "video/mp4", kind: MediaVideo},
	".m4v":  {mime: "video/mp4", kind: MediaVideo},
	".webm": {mime: "video/webm", kind: MediaVideo},
	".mov":  {mime: "video/quicktime", kind: MediaVideo},
	".ogg":  {mime: "video/ogg", kind: MediaVideo},
	".ogv":  {mime: "video/ogg", kind: MediaVideo},
	".mkv":  {mime: "video/x-matroska", kind: MediaVideo},
}

// MediaMIMEForPath 根据路径后缀返回安全的 MIME 类型与内联媒体类别。
func MediaMIMEForPath(relPath string) (string, MediaKind) {
	ext := strings.ToLower(path.Ext(strings.TrimSpace(relPath)))
	if spec, ok := mediaSpecByExt[ext]; ok {
		return spec.mime, spec.kind
	}
	return "application/octet-stream", MediaNone
}
