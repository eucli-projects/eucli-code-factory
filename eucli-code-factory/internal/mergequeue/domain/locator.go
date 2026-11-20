package domain

import (
	"errors"
	"fmt"
	"strings"

	branch "eucli-code-factory/internal/branch/domain"
)

// Cause 是分支在定位中被退回的原因。
type Cause string

const (
	CauseAlone       Cause = "alone"       // 在 main 上单独测试失败
	CauseCombination Cause = "combination" // 与本轮其他分支组合后失败
)

// Describe 返回原因的说明。
func (c Cause) Describe() string {
	switch c {
	case CauseAlone:
		return "在 main 上单独测试失败"
	case CauseCombination:
		return "与本轮其他分支组合后失败"
	}
	panic(fmt.Sprintf("未知的退回原因 %q", string(c)))
}

// Located 是定位出的一个被退回的分支。
type Located struct {
	Branch branch.Name
	Cause  Cause
}

// Outcome 是定位的结果。两者都按原顺序排列。
type Outcome struct {
	Accepted []branch.Name // 可进入 main 的分支；它们叠加后的集合已测试通过
	Rejected []Located
}

type phase int

const (
	phaseWhole       phase = iota // 测试整批
	phaseBisect                   // 二分：测试待定集合
	phaseRest                     // 剔除问题分支后，其余分支整体测试
	phaseIncremental              // 逐个叠加
	phaseDone
)

// Locator 按 D5 定位问题分支：由测试结果驱动的纯状态机。
// 用法：反复调用 Next 取得要在 main 上依次叠加并测试的分支集合，测试后调用 Report 报告结果，
// 直到 Next 报告已结束，再用 Outcome 取得结果。
// 同一集合只测试一次：再次需要时直接沿用已有结果。
type Locator struct {
	cands []branch.Name
	known map[string]bool // 已测试集合的结果，键见 setKey
	phase phase
	ask   []int // 正在等待结果的集合；为空表示尚未决定下一步

	stack [][]int // 二分中待测试的集合，栈顶先测
	alone []int   // 单独测试失败的分支
	rest  []int   // 剔除 alone 后的其余分支
	pos   int     // 逐个叠加时下一个要加入的 rest 下标
	base  []int   // 逐个叠加时已确认可以进入的分支
	combo []int   // 逐个叠加时导致失败的分支

	accepted []int
}

// NewLocator 以本轮候选分支（按排队顺序）开始定位。候选为空时直接结束。
func NewLocator(cands []branch.Name) *Locator {
	l := &Locator{cands: append([]branch.Name(nil), cands...), known: map[string]bool{}}
	if len(cands) == 0 {
		l.phase = phaseDone
	}
	return l
}

// Next 返回下一次要在 main 上依次叠加并测试的分支集合（保持原顺序）；
// 已结束时返回 done 为 true。尚未 Report 时重复调用返回同一集合。
func (l *Locator) Next() (set []branch.Name, done bool) {
	for l.ask == nil && l.phase != phaseDone {
		s := l.query()
		if passed, ok := l.known[setKey(s)]; ok {
			l.apply(s, passed)
			continue
		}
		l.ask = s
	}
	if l.phase == phaseDone {
		return nil, true
	}
	return l.names(l.ask), false
}

// Report 报告上一次 Next 返回的集合的测试结果。
func (l *Locator) Report(passed bool) error {
	if l.ask == nil {
		return errors.New("没有等待结果的测试：请先调用 Next 取得要测试的集合")
	}
	s := l.ask
	l.ask = nil
	l.known[setKey(s)] = passed
	l.apply(s, passed)
	return nil
}

// Outcome 返回定位结果；尚未结束时报错。
func (l *Locator) Outcome() (Outcome, error) {
	if l.phase != phaseDone {
		return Outcome{}, errors.New("定位尚未结束：请继续调用 Next 与 Report")
	}
	causes := map[int]Cause{}
	for _, i := range l.alone {
		causes[i] = CauseAlone
	}
	for _, i := range l.combo {
		causes[i] = CauseCombination
	}
	o := Outcome{Accepted: l.names(l.accepted)}
	for i, n := range l.cands {
		if c, ok := causes[i]; ok {
			o.Rejected = append(o.Rejected, Located{Branch: n, Cause: c})
		}
	}
	return o, nil
}

// query 返回当前阶段需要知道结果的集合。
func (l *Locator) query() []int {
	switch l.phase {
	case phaseWhole:
		return span(0, len(l.cands))
	case phaseBisect:
		return l.stack[len(l.stack)-1]
	case phaseRest:
		return l.rest
	case phaseIncremental:
		return append(append([]int(nil), l.base...), l.rest[l.pos])
	}
	panic(fmt.Sprintf("定位器在阶段 %d 不需要测试", l.phase))
}

// apply 根据集合 s 的测试结果推进状态。
func (l *Locator) apply(s []int, passed bool) {
	switch l.phase {
	case phaseWhole:
		if passed {
			l.finish(s)
			return
		}
		l.phase = phaseBisect
		l.fail(s)
	case phaseBisect:
		l.stack = l.stack[:len(l.stack)-1]
		if !passed {
			l.fail(s)
		}
	case phaseRest:
		if passed {
			l.finish(s)
			return
		}
		l.phase = phaseIncremental
	case phaseIncremental:
		i := l.rest[l.pos]
		if passed {
			l.base = append(l.base, i)
		} else {
			l.combo = append(l.combo, i)
		}
		if l.pos++; l.pos == len(l.rest) {
			l.finish(l.base)
		}
		return
	}
	if l.phase == phaseBisect && len(l.stack) == 0 {
		l.startRest()
	}
}

// fail 处理二分中失败的集合：只有一个分支时它有问题，否则前后两半入栈，前一半先测。
func (l *Locator) fail(s []int) {
	if len(s) == 1 {
		l.alone = append(l.alone, s[0])
		return
	}
	mid := len(s) / 2
	l.stack = append(l.stack, s[mid:], s[:mid])
}

func (l *Locator) startRest() {
	bad := map[int]bool{}
	for _, i := range l.alone {
		bad[i] = true
	}
	for i := range l.cands {
		if !bad[i] {
			l.rest = append(l.rest, i)
		}
	}
	if len(l.rest) == 0 {
		l.finish(nil)
		return
	}
	l.phase = phaseRest
}

func (l *Locator) finish(accepted []int) {
	l.accepted = accepted
	l.phase = phaseDone
}

func (l *Locator) names(s []int) []branch.Name {
	out := make([]branch.Name, len(s))
	for k, i := range s {
		out[k] = l.cands[i]
	}
	return out
}

func span(from, to int) []int {
	out := make([]int, 0, to-from)
	for i := from; i < to; i++ {
		out = append(out, i)
	}
	return out
}

// setKey 是集合的键：集合中的下标总是按原顺序排列，直接拼接即可。
func setKey(s []int) string {
	parts := make([]string, len(s))
	for k, i := range s {
		parts[k] = fmt.Sprint(i)
	}
	return strings.Join(parts, ",")
}
