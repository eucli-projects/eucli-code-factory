package domain

import (
	"fmt"
	"regexp"
)

// Suffix 是实例身份后缀，注入给应用以区分开发实例。
type Suffix string

// 固定角色的身份后缀。
const (
	MainSuffix        Suffix = "main"
	IntegrationSuffix Suffix = "integration"
)

const maxSuffixLen = 32

var suffixPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// ParseSuffix 校验并返回实例身份后缀。
func ParseSuffix(s string) (Suffix, error) {
	if len(s) > maxSuffixLen || !suffixPattern.MatchString(s) {
		return "", fmt.Errorf("实例身份后缀 %q 不合法：应由小写字母、数字和单个连字符组成，长度不超过 %d", s, maxSuffixLen)
	}
	return Suffix(s), nil
}

func (s Suffix) String() string { return string(s) }
