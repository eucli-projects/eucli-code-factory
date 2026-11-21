// Package domain 定义种子：标签、生成方式、指纹格式、种子目录的校验、选用规则、更新与校准判定及序号。
package domain

import (
	"fmt"
	"sort"
	"strings"
	"time"

	branch "eucli-code-factory/internal/branch/domain"
)

// GenerationMode 是种子的生成方式。
type GenerationMode string

const (
	ModeMigrate GenerationMode = "migrate" // 基于上一代种子迁移并校准（尚无种子时从空数据根起步）
	ModeRebuild GenerationMode = "rebuild" // 跳过旧种子，从空数据根重铸
)

// Validate 校验生成方式。
func (m GenerationMode) Validate() error {
	switch m {
	case ModeMigrate, ModeRebuild:
		return nil
	default:
		return fmt.Errorf("生成方式 %q 不合法：应为 %q 或 %q", m, ModeMigrate, ModeRebuild)
	}
}

// ValidateDigest 校验数据指纹：64 位小写十六进制 SHA-256 摘要。
func ValidateDigest(digest string) error {
	if len(digest) != 64 {
		return fmt.Errorf("数据指纹 %q 不合法：应为 64 位小写十六进制 SHA-256 摘要", digest)
	}
	for i := 0; i < len(digest); i++ {
		c := digest[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return fmt.Errorf("数据指纹 %q 不合法：应为 64 位小写十六进制 SHA-256 摘要", digest)
		}
	}
	return nil
}

// Label 是种子的标签。
type Label struct {
	Schema      int            // 应用报告的 schema 版本
	SeedVersion string         // 基线脚本版本；未启用基线脚本时为空
	Mode        GenerationMode // 生成方式：migrate 或 rebuild
	Digest      string         // data\ 目录内容的 sha256 摘要
	Commit      string         // 生成时的 main 提交号
	Time        time.Time      // 生成时间
}

// Validate 校验标签。
func (l Label) Validate() error {
	if l.Schema < 0 {
		return fmt.Errorf("schema 版本 %d 不合法：不能为负", l.Schema)
	}
	if l.SeedVersion != "" {
		if strings.TrimSpace(l.SeedVersion) == "" || strings.ContainsAny(l.SeedVersion, "\r\n") {
			return fmt.Errorf("基线脚本版本 %q 不合法：不能为空白或包含换行", l.SeedVersion)
		}
	}
	if err := l.Mode.Validate(); err != nil {
		return err
	}
	if err := ValidateDigest(l.Digest); err != nil {
		return err
	}
	if err := branch.ValidateCommit(l.Commit); err != nil {
		return fmt.Errorf("生成时的 main %w", err)
	}
	if l.Time.IsZero() {
		return fmt.Errorf("缺少生成时间")
	}
	return nil
}

// Seed 是共享区中的一份种子。
type Seed struct {
	Number int // 序号，从 1 递增
	Label  Label
}

// Validate 校验种子：序号为正，标签合法。
func (s Seed) Validate() error {
	if s.Number <= 0 {
		return fmt.Errorf("种子序号 %d 不合法：应为正整数", s.Number)
	}
	if err := s.Label.Validate(); err != nil {
		return fmt.Errorf("种子 %d 的标签不合法：%w", s.Number, err)
	}
	return nil
}

// Catalog 是共享区中的全部种子，按序号从小到大排列。只能通过 NewCatalog 取得。
type Catalog struct {
	seeds []Seed
}

// NewCatalog 校验种子列表：序号为正且互不相同，标签合法。不合法时说明种子已损坏。
func NewCatalog(seeds []Seed) (Catalog, error) {
	sorted := append([]Seed(nil), seeds...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Number < sorted[j].Number })
	for i, s := range sorted {
		if err := s.Validate(); err != nil {
			return Catalog{}, fmt.Errorf("种子损坏：%w", err)
		}
		if i > 0 && sorted[i-1].Number == s.Number {
			return Catalog{}, fmt.Errorf("种子损坏：序号 %d 重复", s.Number)
		}
	}
	return Catalog{seeds: sorted}, nil
}

// Seeds 返回全部种子，按序号从小到大排列。
func (c Catalog) Seeds() []Seed { return append([]Seed(nil), c.seeds...) }

// Select 按选用规则返回 schema 版本不高于 schema 的种子中序号最大的一份；没有符合的种子时 ok 为 false。
func (c Catalog) Select(schema int) (s Seed, ok bool) {
	for i := len(c.seeds) - 1; i >= 0; i-- {
		if c.seeds[i].Label.Schema <= schema {
			return c.seeds[i], true
		}
	}
	return Seed{}, false
}

// Latest 返回序号最大的种子，即最新的种子；没有种子时 ok 为 false。
func (c Catalog) Latest() (s Seed, ok bool) {
	if len(c.seeds) == 0 {
		return Seed{}, false
	}
	return c.seeds[len(c.seeds)-1], true
}

// NextNumber 返回下一份种子的序号：现有最大序号加一，没有种子时为 1。
func (c Catalog) NextNumber() int {
	if len(c.seeds) == 0 {
		return 1
	}
	return c.seeds[len(c.seeds)-1].Number + 1
}

// NeedsUpdate 判断常规种子更新是否需要生成新种子：
// 尚无种子、schema 版本高于最新种子、或启用了基线脚本且版本与最新种子不一致时返回 true；
// 否则返回 false 及跳过原因。
func NeedsUpdate(latest Seed, hasLatest bool, schema int, seedVersion string, hasSeedVersion bool) (need bool, skipped string) {
	if !hasLatest {
		return true, ""
	}
	if schema > latest.Label.Schema {
		return true, ""
	}
	if hasSeedVersion && seedVersion != latest.Label.SeedVersion {
		return true, ""
	}
	if hasSeedVersion {
		return false, fmt.Sprintf("最新种子 %d 的 schema 版本 %d 不低于应用的 schema 版本 %d，且基线脚本版本 %q 一致",
			latest.Number, latest.Label.Schema, schema, seedVersion)
	}
	return false, fmt.Sprintf("最新种子 %d 的 schema 版本 %d 不低于应用的 schema 版本 %d",
		latest.Number, latest.Label.Schema, schema)
}

// NeedsCalibration 判断实例测试在就绪后、执行 test 前是否需要运行 seed 命令校准基线数据：
// 未启用基线脚本时不校准；未选用任何种子、或分支的基线脚本版本与所选种子不一致时需要校准。
func NeedsCalibration(chosen Seed, hasChosen bool, seedVersion string, hasSeedVersion bool) bool {
	if !hasSeedVersion {
		return false
	}
	if !hasChosen {
		return true
	}
	return seedVersion != chosen.Label.SeedVersion
}
