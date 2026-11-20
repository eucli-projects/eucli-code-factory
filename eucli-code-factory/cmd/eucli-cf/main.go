// eucli-cf 是 eucli-code-factory 的客户端：人与 AI 的命令行入口。
package main

import (
	"os"

	"eucli-code-factory/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout))
}
