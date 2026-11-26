//go:build ignore

// sync.go 将体系仓库根目录 guides\ 下的指南同步到 internal/guide/docs\，供 eucli-cfd 编译期内嵌。
package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
)

var sources = []struct {
	src string
	dst string
}{
	{src: "体系心智与原理解析.md", dst: "mindset.md"},
	{src: "AI使用指南.md", dst: "usage.md"},
	{src: "仓库接入与适配器维护指南.md", dst: "adapter.md"},
	{src: "多分支效率与构建提速指南.md", dst: "perf.md"},
}

func main() {
	srcDir := filepath.Join("..", "..", "..", "guides")
	dstDir := "docs"
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		fatalf("创建目录 %s 失败：%v", dstDir, err)
	}
	for _, item := range sources {
		raw, err := os.ReadFile(filepath.Join(srcDir, item.src))
		if err != nil {
			fatalf("读取 %s 失败：%v", item.src, err)
		}
		normalized := bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
		if err := os.WriteFile(filepath.Join(dstDir, item.dst), normalized, 0o644); err != nil {
			fatalf("写入 %s 失败：%v", item.dst, err)
		}
	}
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
