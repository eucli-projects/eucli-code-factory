// version 查看或递增版本唯一来源 release.json 中的版本。
//
// 标准输出只输出一个 JSON 对象，日志一律写标准错误。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"eucli-cfd-release/internal/release"
)

func main() {
	repo := flag.String("repo", "", "体系仓库根；留空时从当前目录向上查找 release.json")
	bumpValue := flag.String("bump", "", "递增级别：patch、minor 或 major；留空时只查看当前版本")
	flag.Parse()
	if flag.NArg() > 0 {
		fail(fmt.Errorf("多余的参数 %v", flag.Args()))
	}

	root, err := release.ResolveRoot(*repo)
	if err != nil {
		fail(err)
	}
	current, err := release.Read(root)
	if err != nil {
		fail(err)
	}
	if *bumpValue == "" {
		emit(map[string]string{"version": current})
		return
	}
	bump, err := release.ParseBump(*bumpValue)
	if err != nil {
		fail(err)
	}
	next, err := release.Next(current, bump)
	if err != nil {
		fail(err)
	}
	if err := release.Write(root, next); err != nil {
		fail(err)
	}
	fmt.Fprintf(os.Stderr, "版本 %s → %s\n", current, next)
	emit(map[string]string{"version": next, "previous": current})
}

func emit(value map[string]string) {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		fail(fmt.Errorf("输出结果失败：%w", err))
	}
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "版本操作失败：%v\n", err)
	os.Exit(1)
}
