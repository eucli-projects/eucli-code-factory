// Package tomlfile 严格读取 TOML 文件：出现无法识别的键或格式错误时报错并指出位置。
package tomlfile

import (
	"bytes"
	"errors"
	"fmt"
	"os"

	"github.com/pelletier/go-toml/v2"
)

// Read 严格解析 path 到 v。
func Read(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("读取 %s 失败：%w", path, err)
	}
	return Decode(data, path, v)
}

// Decode 严格解析 data 到 v；source 用于在错误中指明来源。
func Decode(data []byte, source string, v any) error {
	err := toml.NewDecoder(bytes.NewReader(data)).DisallowUnknownFields().Decode(v)
	var strict *toml.StrictMissingError
	if errors.As(err, &strict) {
		return fmt.Errorf("%s 中有无法识别的配置项：\n%s", source, strict.String())
	}
	var decode *toml.DecodeError
	if errors.As(err, &decode) {
		return fmt.Errorf("%s 格式错误：\n%s", source, decode.String())
	}
	if err != nil {
		return fmt.Errorf("解析 %s 失败：%w", source, err)
	}
	return nil
}

// DecodeLoose 宽松解析 data 到 v：忽略 v 中没有的键。只用于在严格解析前读取个别字段（如格式版本）。
func DecodeLoose(data []byte, source string, v any) error {
	if err := toml.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%s 格式错误：%w", source, err)
	}
	return nil
}

// Encode 把 v 编码为 TOML。
func Encode(v any) ([]byte, error) {
	return toml.Marshal(v)
}
