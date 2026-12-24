// pack 把服务器 eucli-cfd 编成正式构建并打成基础压缩包，供 fast-window 应用工具商店化。
//
// 标准输出只输出一个 JSON 对象（发布流程按点号路径取成品字段），日志一律写标准错误。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"eucli-cfd-release/internal/pack"
)

func main() {
	repo := flag.String("repo", "", "体系仓库根；留空时从当前目录向上查找 release.json")
	out := flag.String("out", "", "基础压缩包落点；留空时为 <体系仓库根>/.dev-workspace/release")
	flag.Parse()
	if flag.NArg() > 0 {
		fail(fmt.Errorf("多余的参数 %v", flag.Args()))
	}

	artifact, err := pack.Package(pack.Options{RepoRoot: *repo, OutputDir: *out, Log: os.Stderr})
	if err != nil {
		fail(err)
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(artifact); err != nil {
		fail(fmt.Errorf("输出结果失败：%w", err))
	}
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "打包失败：%v\n", err)
	os.Exit(1)
}
