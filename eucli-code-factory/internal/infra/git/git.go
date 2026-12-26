// Package git 通过直接读取并解析 .git 元数据与目录结构提供只读仓库探测与分支/工作树查询，
// 不启动外部 git 进程，也不修改任何仓库文件。
package git

// Reader 是只读 .git 元数据与布局探测器。
type Reader struct{}

// NewReader 创建只读 Git 探测器。
func NewReader() Reader { return Reader{} }
