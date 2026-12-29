package domain

import (
	"fmt"
	"regexp"
)

var commitPattern = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

// ValidateCommit 校验提交号：必须是完整的 40 位（SHA-1）或 64 位（SHA-256）小写十六进制。
func ValidateCommit(commit string) error {
	if !commitPattern.MatchString(commit) {
		return fmt.Errorf("提交号 %q 不合法：应为完整的 40 位或 64 位十六进制", commit)
	}
	return nil
}
