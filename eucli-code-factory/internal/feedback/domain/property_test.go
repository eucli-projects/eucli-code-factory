package domain

import (
	"fmt"
	"math/rand"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

const propertySeed = 20261212

func newPropertyRand() *rand.Rand { return rand.New(rand.NewSource(propertySeed)) }

var propTexts = []string{
	"", " ", "\t\n", "标题", "🙂", "中文🙂 mixed", "a\x00b", strings.Repeat("中", 200),
	strings.Repeat("🙂", 201), strings.Repeat("a", 4001), strings.Repeat("a", 1001),
}

func randomText(r *rand.Rand) string {
	if r.Intn(2) == 0 {
		return propTexts[r.Intn(len(propTexts))]
	}
	runes := []rune("ab 中🙂\t\x00")
	n := r.Intn(40)
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteRune(runes[r.Intn(len(runes))])
	}
	return b.String()
}

func TestPropertyValidateContent(t *testing.T) {
	r := newPropertyRand()
	for i := 0; i < 1000; i++ {
		rawTitle := randomText(r)
		rawDetail := randomText(r)
		title, detail, err := ValidateContent(rawTitle, rawDetail)
		wantTitle := strings.TrimSpace(rawTitle)
		wantDetail := strings.TrimSpace(rawDetail)
		want := wantTitle != "" && utf8.RuneCountInString(wantTitle) <= maxTitleRunes &&
			wantDetail != "" && utf8.RuneCountInString(wantDetail) <= maxDetailRunes
		if (err == nil) != want {
			t.Fatalf("ValidateContent(%q, %q) = %v，参考判定 = %v", rawTitle, rawDetail, err, want)
		}
		if err == nil && (title != wantTitle || detail != wantDetail) {
			t.Fatalf("ValidateContent 未返回去空白后的内容：%q/%q vs %q/%q", title, detail, wantTitle, wantDetail)
		}
	}
}

func TestPropertyNextID(t *testing.T) {
	r := newPropertyRand()
	ids := []string{"", "fb-0001", "fb-0009", "fb-0010", "fb-x", "fb--1", "fb-9999", "xx", "fb-", "fb-00001"}
	for i := 0; i < 500; i++ {
		n := r.Intn(10)
		entries := make([]Entry, 0, n)
		maxNum := 0
		for j := 0; j < n; j++ {
			id := ids[r.Intn(len(ids))]
			entries = append(entries, Entry{ID: id})
			if suffix, ok := strings.CutPrefix(id, "fb-"); ok {
				if value, err := strconv.Atoi(suffix); err == nil && value > maxNum {
					maxNum = value
				}
			}
		}
		want := fmt.Sprintf("fb-%04d", maxNum+1)
		if got := NextID(entries); got != want {
			t.Fatalf("NextID(%v) = %q，应为 %q", entries, got, want)
		}
	}
}

func TestPropertyFilter(t *testing.T) {
	r := newPropertyRand()
	statuses := []Status{StatusOpen, StatusResolved, StatusDismissed}
	kinds := []Kind{KindPain, KindBug, KindIdea, KindDoc}
	for i := 0; i < 300; i++ {
		entries := make([]Entry, 0, 20)
		for j := 0; j < r.Intn(20); j++ {
			entries = append(entries, Entry{
				ID:     fmt.Sprintf("fb-%04d", j+1),
				Status: statuses[r.Intn(len(statuses))],
				Kind:   kinds[r.Intn(len(kinds))],
			})
		}
		rawStatus := []string{"", "all", "open", "resolved", "dismissed", "bogus"}[r.Intn(6)]
		rawKind := []string{"", "pain", "bug", "idea", "doc", "nope"}[r.Intn(6)]
		filtered, err := Filter(entries, rawStatus, rawKind)
		statusOK := rawStatus == "" || rawStatus == "all" || rawStatus == "open" || rawStatus == "resolved" || rawStatus == "dismissed"
		kindOK := rawKind == "" || rawKind == "pain" || rawKind == "bug" || rawKind == "idea" || rawKind == "doc"
		if (err == nil) != (statusOK && kindOK) {
			t.Fatalf("Filter(%q, %q) = %v，参考判定 = %v", rawStatus, rawKind, err, statusOK && kindOK)
		}
		if err != nil {
			continue
		}
		wantCount := 0
		for _, entry := range entries {
			if rawStatus != "" && rawStatus != "all" && string(entry.Status) != rawStatus {
				continue
			}
			if rawKind != "" && string(entry.Kind) != rawKind {
				continue
			}
			wantCount++
		}
		if len(filtered) != wantCount {
			t.Fatalf("Filter 结果数 %d，应为 %d", len(filtered), wantCount)
		}
	}
}

func TestPropertyUpdateStatus(t *testing.T) {
	r := newPropertyRand()
	statuses := []Status{StatusOpen, StatusResolved, StatusDismissed}
	now := time.Date(2026, 12, 12, 8, 0, 0, 0, time.UTC)
	for i := 0; i < 500; i++ {
		entries := make([]Entry, 0, 5)
		for j := 0; j < r.Intn(5)+1; j++ {
			entries = append(entries, Entry{
				ID:     fmt.Sprintf("fb-%04d", j+1),
				Status: statuses[r.Intn(len(statuses))],
				Note:   "旧备注",
			})
		}
		original := make([]Entry, len(entries))
		copy(original, entries)
		id := entries[r.Intn(len(entries))].ID
		if r.Intn(5) == 0 {
			id = "fb-9999"
		}
		status := statuses[r.Intn(len(statuses))]
		note := []string{"", "备注", "中文🙂", strings.Repeat("a", maxNoteRunes), strings.Repeat("a", maxNoteRunes+1)}[r.Intn(5)]
		updated, target, err := UpdateStatus(entries, id, status, note, now)
		if id == "fb-9999" {
			if err == nil {
				t.Fatalf("不存在的反馈 %s 应报错", id)
			}
			continue
		}
		if utf8.RuneCountInString(strings.TrimSpace(note)) > maxNoteRunes {
			if err == nil {
				t.Fatalf("超长备注应报错：%d 个字符", utf8.RuneCountInString(note))
			}
			continue
		}
		if err != nil {
			t.Fatalf("更新已存在的反馈失败：%v", err)
		}
		_ = updated
		if !reflect.DeepEqual(entries, original) {
			t.Fatalf("UpdateStatus 不应改写传入的切片")
		}
		if target.ID != id || target.Status != status {
			t.Fatalf("返回的记录不对：%+v", target)
		}
		cleanNote := strings.TrimSpace(note)
		if status == StatusOpen {
			if target.ResolvedAt != nil {
				t.Fatalf("重新打开后不应保留解决时间：%+v", target)
			}
			if target.Note != cleanNote {
				t.Fatalf("open 状态应写入备注：%q，应为 %q", target.Note, cleanNote)
			}
			continue
		}
		if target.ResolvedAt == nil || !target.ResolvedAt.Equal(now.UTC()) {
			t.Fatalf("非 open 状态应记录解决时间：%+v", target)
		}
		if cleanNote != "" && target.Note != cleanNote {
			t.Fatalf("非空备注应写入：%q，应为 %q", target.Note, cleanNote)
		}
		if cleanNote == "" && target.Note != "旧备注" {
			t.Fatalf("空备注不应覆盖旧备注：%q", target.Note)
		}
	}
}
