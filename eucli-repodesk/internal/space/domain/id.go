package domain

import (
	"encoding/hex"
	"fmt"
	"regexp"
)

// ID 是开发空间的唯一标识，创建开发空间时生成，之后不可修改。
type ID string

// IDBytes 是生成 ID 所需的随机字节数。
const IDBytes = 8

var idPattern = regexp.MustCompile(`^[0-9a-f]{16}$`)

// NewID 由随机字节生成 ID。随机字节由调用方提供，领域层不做 I/O。
func NewID(random [IDBytes]byte) ID {
	return ID(hex.EncodeToString(random[:]))
}

// ParseID 校验并返回 ID。
func ParseID(s string) (ID, error) {
	if !idPattern.MatchString(s) {
		return "", fmt.Errorf("开发空间 ID %q 不合法：应为 16 位小写十六进制", s)
	}
	return ID(s), nil
}

func (id ID) String() string { return string(id) }
