package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Status 是适配器命令报告的结果状态。
type Status string

const (
	StatusOK            Status = "ok"
	StatusFailed        Status = "failed"
	StatusNotApplicable Status = "not-applicable"
)

// Outcome 是一次适配器命令的结果。
type Outcome struct {
	Status Status
	Data   json.RawMessage // 由各命令约定，可能为空
	Reason string          // 失败原因
}

// ContractViolation 表示适配器命令的输出违反契约。
type ContractViolation struct {
	Command Command
	Problem string
}

func (e *ContractViolation) Error() string {
	return fmt.Sprintf("适配器命令 %s 违反契约：%s", e.Command, e.Problem)
}

// Interpret 按契约解读命令的退出码与标准输出。
// 标准输出必须只有一个 JSON 对象；退出码 0 对应 ok 或 not-applicable，非 0 对应 failed。
func Interpret(cmd Command, exitCode int, stdout []byte) (Outcome, error) {
	violation := func(format string, args ...any) (Outcome, error) {
		return Outcome{}, &ContractViolation{Command: cmd, Problem: fmt.Sprintf(format, args...)}
	}

	trimmed := bytes.TrimSpace(stdout)
	if len(trimmed) == 0 {
		return violation("标准输出为空，应输出一个 JSON 对象（退出码 %d）", exitCode)
	}
	var raw struct {
		Status string          `json:"status"`
		Data   json.RawMessage `json:"data"`
		Reason string          `json:"reason"`
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return violation("标准输出不是契约规定的 JSON 对象：%v", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return violation("标准输出只能包含一个 JSON 对象")
	}

	out := Outcome{Status: Status(raw.Status), Data: raw.Data, Reason: raw.Reason}
	switch out.Status {
	case StatusOK, StatusNotApplicable:
		if exitCode != 0 {
			return violation("退出码 %d 与状态 %s 不一致", exitCode, out.Status)
		}
	case StatusFailed:
		if exitCode == 0 {
			return violation("退出码 0 与状态 failed 不一致")
		}
		if strings.TrimSpace(out.Reason) == "" {
			return violation("状态为 failed 时必须给出 reason")
		}
	default:
		return violation("状态 %q 不合法：应为 ok、failed 或 not-applicable", raw.Status)
	}
	return out, nil
}
