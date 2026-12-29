package datadir

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveGivenValueWins(t *testing.T) {
	got, err := Resolve("  ")
	if err != nil {
		t.Fatal(err)
	}
	if got == "" {
		t.Fatal("空值应走默认规则")
	}

	dir := t.TempDir()
	want, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Resolve(dir); err != nil || got != want {
		t.Fatalf("显式目录应原样解析为绝对路径：got=%q want=%q err=%v", got, want, err)
	}
}

func TestResolveDefaultFollowsExecutable(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(executable)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(filepath.Dir(resolved), RelativeToExecutable)

	got, err := Resolve("")
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("默认数据目录应跟随程序目录：got=%q want=%q", got, want)
	}
}

func TestResolveRelativeGivenResolvesAgainstWorkingDir(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	got, err := Resolve("mydata")
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.Abs("mydata")
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("相对路径应按工作目录解析：got=%q want=%q", got, want)
	}
}
