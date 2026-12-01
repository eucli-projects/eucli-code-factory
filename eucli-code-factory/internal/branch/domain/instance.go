package domain

import (
	"fmt"
	"regexp"
)

// Instance 是实例身份：由分支名推导，供应用区分不同分支启动的实例（应用标识、数据目录等）。
type Instance string

const maxInstanceLen = 32

var instancePattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// ParseInstance 校验并返回实例身份。
func ParseInstance(s string) (Instance, error) {
	if len(s) > maxInstanceLen || !instancePattern.MatchString(s) {
		return "", fmt.Errorf("实例身份 %q 不合法：应由小写字母、数字和单个连字符组成，长度不超过 %d", s, maxInstanceLen)
	}
	return Instance(s), nil
}

func (i Instance) String() string { return string(i) }
