package domain

import "testing"

func TestValidateSlugAndParseName(t *testing.T) {
	if got, err := ValidateSlug(" sync-engine "); err != nil || got != "sync-engine" {
		t.Fatalf("合法 slug 校验失败：(%q, %v)", got, err)
	}
	for _, bad := range []string{"", "Sync", "a_b", "a--b", "-abc", "abc-", "a/b"} {
		if _, err := ValidateSlug(bad); err == nil {
			t.Errorf("非法 slug %q 应当报错", bad)
		}
	}

	n, err := ParseName("012-sync-engine")
	if err != nil || n.Number() != 12 || n.Slug() != "sync-engine" || n.String() != "012-sync-engine" {
		t.Fatalf("ParseName 失败：(%+v, %v)", n, err)
	}
	for _, bad := range []string{"12-sync", "0012-sync", "001-Sync", "sync-engine", "001-a/b"} {
		if _, err := ParseName(bad); err == nil {
			t.Errorf("非法任务名 %q 应当报错", bad)
		}
	}
}

func TestNextNameAvoidsCollisions(t *testing.T) {
	got, err := NextName(nil, "init-setup")
	if err != nil || got.String() != "001-init-setup" {
		t.Fatalf("空列表应分配 001-init-setup，实际：(%q, %v)", got.String(), err)
	}
	existing := []string{"001-alpha", "004-beta", "notes", "002-gamma"}
	got, err = NextName(existing, "delta")
	if err != nil || got.String() != "005-delta" {
		t.Fatalf("应顺延至 005-delta，实际：(%q, %v)", got.String(), err)
	}
	if _, err := NextName([]string{"999-last"}, "overflow"); err == nil {
		t.Fatal("达到 999 上限时应当报错")
	}
}
