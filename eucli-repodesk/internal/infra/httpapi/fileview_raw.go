package httpapi

import (
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"

	fileview "eucli-repodesk/internal/fileview/domain"
)

// withRawFileRoutes 在统一鉴权与版本守卫内部拦截 /v1/spaces/{id}/files/raw 原始流式读取请求，
// 其余 JSON API 继续交由 OpenAPI 生成的路由处理。
func (s *Server) withRawFileRoutes(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if spaceID, ok := matchSpaceRawFilePath(r.URL.Path); ok {
			s.serveRawFile(w, r, spaceID)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func matchSpaceRawFilePath(rawPath string) (string, bool) {
	rest, ok := strings.CutPrefix(rawPath, "/v1/spaces/")
	if !ok {
		return "", false
	}
	idPart, ok := strings.CutSuffix(rest, "/files/raw")
	if !ok || idPart == "" || strings.Contains(idPart, "/") {
		return "", false
	}
	decoded, err := url.PathUnescape(idPart)
	if err != nil || decoded == "" {
		return "", false
	}
	return decoded, true
}

func (s *Server) serveRawFile(w http.ResponseWriter, r *http.Request, rawID string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET 与 HEAD 读取原始文件")
		return
	}
	svc, id, err := s.fileViewFor(rawID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	q := r.URL.Query()
	scope := fileview.Scope(q.Get("scope"))
	filePath := q.Get("path")
	if scope == "" || filePath == "" {
		writeError(w, http.StatusBadRequest, "缺少必填查询参数 scope 或 path")
		return
	}

	raw, err := svc.OpenRawFile(r.Context(), id, q.Get("repo"), scope, q.Get("target"), filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeError(w, http.StatusNotFound, "文件不存在")
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	defer func() { _ = raw.Reader.Close() }()

	if raw.ContentType != "" {
		w.Header().Set("Content-Type", raw.ContentType)
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, raw.Name, raw.ModTime, raw.Reader)
}
