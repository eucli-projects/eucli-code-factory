package domain

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestSchemaVersion(t *testing.T) {
	ok := func(data string) Outcome { return Outcome{Status: StatusOK, Data: json.RawMessage(data)} }

	for data, want := range map[string]int{`{"version":0}`: 0, `{"version": 7}`: 7, " {\"version\":12}\n": 12} {
		v, applicable, err := SchemaVersion(ok(data))
		if err != nil || !applicable || v != want {
			t.Errorf("data %q：应得到版本 %d，实际 %d、%v、%v", data, want, v, applicable, err)
		}
	}

	if _, applicable, err := SchemaVersion(Outcome{Status: StatusNotApplicable}); err != nil || applicable {
		t.Fatalf("not-applicable 应为不适用：%v、%v", applicable, err)
	}

	if _, _, err := SchemaVersion(Outcome{Status: StatusFailed, Reason: "构建产物缺失"}); err == nil || err.Error() != "构建产物缺失" {
		t.Fatalf("failed 应返回失败原因，实际：%v", err)
	}

	violations := map[string]string{
		"缺少 data":  ``,
		"null":     `null`,
		"缺少版本":     `{}`,
		"版本为 null": `{"version":null}`,
		"字符串版本":    `{"version":"3"}`,
		"小数版本":     `{"version":1.5}`,
		"负数版本":     `{"version":-1}`,
		"超出范围":     `{"version":99999999999999999999}`,
		"未知字段":     `{"version":1,"name":"x"}`,
		"不是对象":     `[1]`,
		"两个对象":     `{"version":1}{"version":2}`,
	}
	for label, data := range violations {
		_, _, err := SchemaVersion(ok(data))
		var cv *ContractViolation
		if !errors.As(err, &cv) || cv.Command != CmdSchemaVersion {
			t.Errorf("%s：应判为 schema-version 违反契约，实际：%v", label, err)
		}
	}
}

func TestSeedVersion(t *testing.T) {
	ok := func(data string) Outcome { return Outcome{Status: StatusOK, Data: json.RawMessage(data)} }

	for data, want := range map[string]string{
		`{"version":"v1"}`:            "v1",
		`{"version": "2026-11-21-a"}`: "2026-11-21-a",
		" {\"version\":\"sha256:abc\"}\n": "sha256:abc",
	} {
		v, applicable, err := SeedVersion(ok(data))
		if err != nil || !applicable || v != want {
			t.Errorf("data %q：应得到版本 %q，实际 %q、%v、%v", data, want, v, applicable, err)
		}
	}

	if _, applicable, err := SeedVersion(Outcome{Status: StatusNotApplicable}); err != nil || applicable {
		t.Fatalf("not-applicable 应为不适用：%v、%v", applicable, err)
	}

	if _, _, err := SeedVersion(Outcome{Status: StatusFailed, Reason: "脚本缺失"}); err == nil || err.Error() != "脚本缺失" {
		t.Fatalf("failed 应返回失败原因，实际：%v", err)
	}

	violations := map[string]string{
		"缺少 data":  ``,
		"null":     `null`,
		"缺少版本":     `{}`,
		"版本为 null": `{"version":null}`,
		"数字版本":     `{"version":1}`,
		"空字符串":     `{"version":""}`,
		"纯空白":      `{"version":"   "}`,
		"含换行":      `{"version":"v1\nv2"}`,
		"未知字段":     `{"version":"v1","name":"x"}`,
		"不是对象":     `["v1"]`,
		"两个对象":     `{"version":"v1"}{"version":"v2"}`,
	}
	for label, data := range violations {
		_, _, err := SeedVersion(ok(data))
		var cv *ContractViolation
		if !errors.As(err, &cv) || cv.Command != CmdSeedVersion {
			t.Errorf("%s：应判为 seed-version 违反契约，实际：%v", label, err)
		}
	}
}
