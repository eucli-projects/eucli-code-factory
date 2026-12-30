package console

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// 壁纸素材落在数据目录：<dataDir>/wallpapers/<id>.<ext>。
// 元数据（预设清单、取景视角与当前激活项）保存在 appearance.json，本文件仅负责素材读写与路径校验。
const (
	wallpaperDirName  = "wallpapers"
	wallpaperMaxBytes = 12 << 20
)

var wallpaperIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

var wallpaperMimeByExt = map[string]string{
	"png":  "image/png",
	"jpg":  "image/jpeg",
	"jpeg": "image/jpeg",
	"webp": "image/webp",
	"gif":  "image/gif",
}

type wallpaperAsset struct {
	name string
	ext  string
}

func parseWallpaperRelPath(relPath string) (wallpaperAsset, error) {
	normalized := strings.TrimSpace(filepath.ToSlash(relPath))
	parts := strings.Split(normalized, "/")
	if len(parts) != 2 || parts[0] != wallpaperDirName {
		return wallpaperAsset{}, &paramsError{msg: "壁纸相对路径不合法"}
	}
	file := parts[1]
	dot := strings.LastIndex(file, ".")
	if dot <= 0 || dot == len(file)-1 {
		return wallpaperAsset{}, &paramsError{msg: "壁纸文件名不合法"}
	}
	id := file[:dot]
	ext := strings.ToLower(file[dot+1:])
	if !wallpaperIDPattern.MatchString(id) {
		return wallpaperAsset{}, &paramsError{msg: "壁纸标识不合法"}
	}
	if _, ok := wallpaperMimeByExt[ext]; !ok {
		return wallpaperAsset{}, &paramsError{msg: "不支持的壁纸图片格式"}
	}
	return wallpaperAsset{name: file, ext: ext}, nil
}

func parseWallpaperDataURL(dataURL string) (string, string, error) {
	raw := strings.TrimSpace(dataURL)
	if !strings.HasPrefix(raw, "data:") {
		return "", "", &paramsError{msg: "壁纸内容必须是 data URL"}
	}
	comma := strings.Index(raw, ",")
	if comma <= 0 {
		return "", "", &paramsError{msg: "壁纸 data URL 缺少内容载荷"}
	}
	header := raw[len("data:"):comma]
	payload := raw[comma+1:]
	lowerHeader := strings.ToLower(header)
	if !strings.HasSuffix(lowerHeader, ";base64") {
		return "", "", &paramsError{msg: "壁纸 data URL 必须使用 base64 编码"}
	}
	mime := strings.TrimSpace(lowerHeader[:len(lowerHeader)-len(";base64")])
	if mime == "" || payload == "" {
		return "", "", &paramsError{msg: "壁纸 MIME 类型或内容不能为空"}
	}
	return mime, payload, nil
}

func wallpaperFilePath(dataDir string, asset wallpaperAsset) string {
	return filepath.Join(dataDir, wallpaperDirName, asset.name)
}

func writeWallpaperFile(dataDir, relPath, dataURL string) error {
	asset, err := parseWallpaperRelPath(relPath)
	if err != nil {
		return err
	}
	mime, payload, err := parseWallpaperDataURL(dataURL)
	if err != nil {
		return err
	}
	if wallpaperMimeByExt[asset.ext] != mime {
		return &paramsError{msg: "壁纸后缀与图片 MIME 类型不匹配"}
	}
	decoded, err := base64.StdEncoding.DecodeString(payload)
	if err != nil || len(decoded) == 0 {
		return &paramsError{msg: "解析壁纸 base64 内容失败"}
	}
	if len(decoded) > wallpaperMaxBytes {
		return &paramsError{msg: fmt.Sprintf("壁纸体积超过 %dMB 上限", wallpaperMaxBytes>>20)}
	}
	dir := filepath.Join(dataDir, wallpaperDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	dest := wallpaperFilePath(dataDir, asset)
	tmp := dest + ".tmp"
	if err := os.WriteFile(tmp, decoded, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, dest)
}

func readWallpaperFile(dataDir, relPath string) (string, error) {
	asset, err := parseWallpaperRelPath(relPath)
	if err != nil {
		return "", err
	}
	raw, err := os.ReadFile(wallpaperFilePath(dataDir, asset))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", errors.New("壁纸文件不存在")
		}
		return "", err
	}
	if len(raw) == 0 {
		return "", errors.New("壁纸文件为空")
	}
	mime := wallpaperMimeByExt[asset.ext]
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(raw), nil
}

func removeWallpaperFile(dataDir, relPath string) error {
	asset, err := parseWallpaperRelPath(relPath)
	if err != nil {
		return err
	}
	if err := os.Remove(wallpaperFilePath(dataDir, asset)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
