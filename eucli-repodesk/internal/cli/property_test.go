package cli

import (
	"flag"
	"math/rand"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"eucli-repodesk/internal/infra/rddclient"
)

const propertySeed = 20261212

func newPropertyRand() *rand.Rand { return rand.New(rand.NewSource(propertySeed)) }

// flagModel 是 flags 解析的参考模型：选项可出现在位置参数前后，首个 "--" 之后全是位置参数。
type flagModel struct {
	positionals []string
	space       string
	failed      bool
}

func parseFlagModel(args []string) flagModel {
	var model flagModel
	var tail []string
	for i, arg := range args {
		if arg == "--" {
			args, tail = args[:i], args[i+1:]
			break
		}
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--space":
			if i+1 >= len(args) {
				model.failed = true
				return model
			}
			model.space = args[i+1]
			i++
		case strings.HasPrefix(arg, "--space="):
			model.space = strings.TrimPrefix(arg, "--space=")
		case strings.HasPrefix(arg, "-") && arg != "-":
			model.failed = true
			return model
		default:
			model.positionals = append(model.positionals, arg)
		}
	}
	model.positionals = append(model.positionals, tail...)
	return model
}

func TestPropertyFlagsMatchesModel(t *testing.T) {
	r := newPropertyRand()
	bare := []string{"j-1", "j-2", "中文", "🙂", "a b", "-", "", "build", "--release"}
	values := []string{"", "001-a/x", "0123456789abcdef", "x y", "中文"}
	for i := 0; i < 1000; i++ {
		n := r.Intn(8)
		args := make([]string, 0, n)
		for j := 0; j < n; j++ {
			switch r.Intn(5) {
			case 0:
				args = append(args, "--space", values[r.Intn(len(values))])
			case 1:
				args = append(args, "--space="+values[r.Intn(len(values))])
			case 2:
				args = append(args, "--")
			default:
				if r.Intn(4) == 0 {
					args = append(args, "--space") // 可能落在末尾，构成缺失取值
				} else {
					args = append(args, bare[r.Intn(len(bare))])
				}
			}
		}
		model := parseFlagModel(args)
		var space string
		pos, err := flags("t", args, 0, -1, func(fs *flag.FlagSet) {
			fs.StringVar(&space, "space", "", "开发空间 ID")
		})
		if (err != nil) != model.failed {
			t.Fatalf("flags(%q) = %v，参考判定 failed=%v", args, err, model.failed)
		}
		if err != nil {
			continue
		}
		if !reflect.DeepEqual(pos, model.positionals) || space != model.space {
			t.Fatalf("flags(%q) = 位置 %v, space %q，应为 %v, %q", args, pos, space, model.positionals, model.space)
		}
	}
}

func TestPropertyMaskKeyNeverLeaks(t *testing.T) {
	r := newPropertyRand()
	corpus := []string{
		"", "a", "abcd", "abcde", "abcdef123456", "***", "*****", "密钥", "密钥密钥", "🙂🙂🙂🙂🙂",
		"中文Key123", "\x00\x01\x02", strings.Repeat("k", 128), strings.Repeat("中", 64),
	}
	for i := 0; i < 1000; i++ {
		key := corpus[r.Intn(len(corpus))]
		if r.Intn(2) == 0 {
			runes := []rune("ab中🙂*")
			var b strings.Builder
			for j := 0; j < r.Intn(10); j++ {
				b.WriteRune(runes[r.Intn(len(runes))])
			}
			key = b.String()
		}
		masked := rddclient.MaskKey(key)
		if !utf8.ValidString(masked) {
			t.Fatalf("MaskKey(%q) = %q 不是合法 UTF-8", key, masked)
		}
		runes := []rune(key)
		if len(runes) <= 4 {
			if masked != strings.Repeat("*", len(runes)) {
				t.Fatalf("短 Key %q 应全部打码，实际 %q", key, masked)
			}
			continue
		}
		want := string(runes[:4]) + strings.Repeat("*", 8)
		if masked != want {
			t.Fatalf("MaskKey(%q) = %q，应为 %q", key, masked, want)
		}
		if leaksPlaintext(masked, key) {
			t.Fatalf("打码结果 %q 泄露了完整 Key %q", masked, key)
		}
	}
}

// leaksPlaintext 判断打码结果是否完整回显了 Key。Key 第 4 个字符之后若全是 *，
// 打码原文与掩码字符重合只是巧合，不构成泄露。
func leaksPlaintext(masked, key string) bool {
	runes := []rune(key)
	if len(runes) <= 4 {
		return false
	}
	for _, r := range runes[4:] {
		if r != '*' {
			return strings.Contains(masked, key)
		}
	}
	return false
}

// FuzzCLIParse 用任意参数组合驱动命令解析，确认不 panic 且位置参数只来自输入。
func FuzzCLIParse(f *testing.F) {
	f.Add("branch\x00new\x00001-a/x")
	f.Add("--space\x00012abc\x00status")
	f.Add("--\x00--space\x00-x")
	f.Add("")
	f.Fuzz(func(t *testing.T, raw string) {
		args := strings.Split(raw, "\x00")
		if len(args) > 32 {
			args = args[:32]
		}
		var space string
		pos, err := flags("t", args, 0, -1, func(fs *flag.FlagSet) {
			fs.StringVar(&space, "space", "", "开发空间 ID")
		})
		if err != nil {
			return
		}
		if len(pos) > len(args) {
			t.Fatalf("位置参数多于输入：%q → %v", args, pos)
		}
		seen := map[string]int{}
		for _, arg := range args {
			seen[arg]++
		}
		for _, item := range pos {
			if seen[item] == 0 {
				t.Fatalf("位置参数 %q 不在输入 %q 中", item, args)
			}
			seen[item]--
		}
		_ = space
	})
}

// FuzzMaskKey 用任意字符串驱动打码，确认输出永远是合法 UTF-8 且不含完整明文。
func FuzzMaskKey(f *testing.F) {
	for _, seed := range []string{"", "a", "abcd", "abcde", "密钥密钥", "🙂🙂🙂🙂🙂", "000\xef\xbf"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, key string) {
		masked := rddclient.MaskKey(key)
		if !utf8.ValidString(masked) {
			t.Fatalf("MaskKey(%q) = %q 不是合法 UTF-8", key, masked)
		}
		if !utf8.ValidString(key) {
			wantLen := len(key)
			if wantLen > 8 {
				wantLen = 8
			}
			if masked != strings.Repeat("*", wantLen) {
				t.Fatalf("非法 UTF-8 Key %q 应全量打码，实际 %q", key, masked)
			}
			if leaksPlaintext(masked, key) {
				t.Fatalf("非法 UTF-8 打码结果 %q 泄露了完整 Key %q", masked, key)
			}
			return
		}
		runes := []rune(key)
		if len(runes) <= 4 {
			if masked != strings.Repeat("*", len(runes)) {
				t.Fatalf("短 Key %q 应全部打码，实际 %q", key, masked)
			}
			return
		}
		if masked != string(runes[:4])+strings.Repeat("*", 8) {
			t.Fatalf("MaskKey(%q) = %q", key, masked)
		}
		if leaksPlaintext(masked, key) {
			t.Fatalf("打码结果 %q 泄露了完整 Key %q", masked, key)
		}
	})
}
