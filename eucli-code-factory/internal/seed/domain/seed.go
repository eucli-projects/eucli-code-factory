// Package domain 定义种子：标签、种子目录的校验、选用规则与序号。
package domain

import (
	"fmt"
	"sort"
	"time"

	branch "eucli-code-factory/internal/branch/domain"
)

// Label 是种子的标签。
type Label struct {
	Schema int       // 应用报告的 schema 版本
	Commit string    // 生成时的 main 提交号
	Time   time.Time // 生成时间
}

// Validate 校验标签。
func (l Label) Validate() error {
	if l.Schema < 0 {
		return fmt.Errorf("schema 版本 %d 不合法：不能为负", l.Schema)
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

// Select 按选用规则（D15）返回 schema 版本不高于 schema 的种子中序号最大的一份；没有符合的种子时 ok 为 false。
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
