package console

import (
	"io"
	"net/http"
	"net/url"
	"strings"

	"eucli-repodesk/internal/api"
	"eucli-repodesk/internal/infra/rddclient"
)

// mediaHTTPClient 专用于流式转发原始图片与高清视频字节：不设整请求硬超时，完全跟随客户端取消上下文。
var mediaHTTPClient = &http.Client{}

var forwardedMediaReqHeaders = []string{
	"Range",
	"If-Range",
	"If-Modified-Since",
	"If-None-Match",
}

var forwardedMediaRespHeaders = []string{
	"Content-Type",
	"Content-Length",
	"Content-Range",
	"Accept-Ranges",
	"ETag",
	"Last-Modified",
	"Cache-Control",
	"X-Content-Type-Options",
}

func (s *Service) serveMedia(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	spaceID := strings.TrimSpace(q.Get("space"))
	scope := strings.TrimSpace(q.Get("scope"))
	filePath := q.Get("path")
	if spaceID == "" || scope == "" || filePath == "" {
		http.Error(w, "missing required parameters: space, scope, path", http.StatusBadRequest)
		return
	}

	serverURL, apiKey, err := s.connectionTarget(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}

	upstreamURL, err := buildUpstreamMediaURL(serverURL, spaceID, scope, q.Get("repo"), q.Get("target"), filePath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	req, err := http.NewRequestWithContext(r.Context(), r.Method, upstreamURL, nil)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set(api.VersionHeader, api.APIVersion)
	for _, h := range forwardedMediaReqHeaders {
		if v := r.Header.Get(h); v != "" {
			req.Header.Set(h, v)
		}
	}

	resp, err := mediaHTTPClient.Do(req)
	if err != nil {
		http.Error(w, rddclient.Unreachable(serverURL, err).Error(), http.StatusBadGateway)
		return
	}
	defer func() { _ = resp.Body.Close() }()

	for _, h := range forwardedMediaRespHeaders {
		if v := resp.Header.Get(h); v != "" {
			w.Header().Set(h, v)
		}
	}
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.WriteHeader(resp.StatusCode)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, resp.Body)
	}
}

func buildUpstreamMediaURL(serverURL, spaceID, scope, repo, target, filePath string) (string, error) {
	base, err := url.Parse(strings.TrimRight(serverURL, "/"))
	if err != nil {
		return "", err
	}
	base.Path = strings.TrimRight(base.Path, "/") + "/v1/spaces/" + url.PathEscape(spaceID) + "/files/raw"
	params := url.Values{}
	params.Set("scope", scope)
	params.Set("path", filePath)
	if repo != "" {
		params.Set("repo", repo)
	}
	if target != "" {
		params.Set("target", target)
	}
	base.RawQuery = params.Encode()
	return base.String(), nil
}
