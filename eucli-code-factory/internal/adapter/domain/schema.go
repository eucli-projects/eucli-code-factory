package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// SchemaVersion 从 schema-version 命令的结果中取得应用的 schema 版本（D13）。
// not-applicable 时 applicable 为 false：应用没有 schema；ok 时 data 必须是 {"version": 非负整数}，否则违反契约。
// 状态为 failed 时返回以失败原因为内容的错误。
func SchemaVersion(out Outcome) (version int, applicable bool, err error) {
	switch out.Status {
	case StatusNotApplicable:
		return 0, false, nil
	case StatusFailed:
		return 0, false, errors.New(out.Reason)
	case StatusOK:
	default:
		return 0, false, fmt.Errorf("schema-version 的结果状态 %q 不合法", out.Status)
	}

	violation := func(format string, args ...any) (int, bool, error) {
		return 0, false, &ContractViolation{Command: CmdSchemaVersion, Problem: fmt.Sprintf(format, args...)}
	}
	var data struct {
		Version *int `json:"version"`
	}
	dec := json.NewDecoder(bytes.NewReader(out.Data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&data); err != nil {
		return violation(`data 应为 {"version": 非负整数}：%v`, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return violation("data 只能包含一个 JSON 对象")
	}
	if data.Version == nil {
		return violation(`data 缺少 version，应为 {"version": 非负整数}`)
	}
	if *data.Version < 0 {
		return violation("version %d 不合法：不能为负", *data.Version)
	}
	return *data.Version, true, nil
}
