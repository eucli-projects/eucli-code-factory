package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// SeedVersion 从 seed-version 命令的结果中取得基线数据脚本的版本标识。
// not-applicable 时 applicable 为 false：仓库未启用基线脚本；ok 时 data 必须是 {"version": 非空字符串}，否则违反契约。
// 状态为 failed 时返回以失败原因为内容的错误。
func SeedVersion(out Outcome) (version string, applicable bool, err error) {
	switch out.Status {
	case StatusNotApplicable:
		return "", false, nil
	case StatusFailed:
		return "", false, errors.New(out.Reason)
	case StatusOK:
	default:
		return "", false, fmt.Errorf("seed-version 的结果状态 %q 不合法", out.Status)
	}

	violation := func(format string, args ...any) (string, bool, error) {
		return "", false, &ContractViolation{Command: CmdSeedVersion, Problem: fmt.Sprintf(format, args...)}
	}
	var data struct {
		Version *string `json:"version"`
	}
	dec := json.NewDecoder(bytes.NewReader(out.Data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&data); err != nil {
		return violation(`data 应为 {"version": 非空字符串}：%v`, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return violation("data 只能包含一个 JSON 对象")
	}
	if data.Version == nil {
		return violation(`data 缺少 version，应为 {"version": 非空字符串}`)
	}
	if strings.TrimSpace(*data.Version) == "" {
		return violation("version 不能为空")
	}
	if strings.ContainsAny(*data.Version, "\r\n") {
		return violation("version %q 不能包含换行", *data.Version)
	}
	return *data.Version, true, nil
}
