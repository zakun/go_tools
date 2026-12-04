package import_question

import (
	"runtime"
	"testing"
)

func TestDefaultWorkers(t *testing.T) {
	n := defaultWorkers()

	if n < 1 {
		t.Fatalf("defaultWorkers 必须 >= 1，实际 %d", n)
	}
	if n > 8 {
		t.Fatalf("defaultWorkers 不能超过 8，实际 %d（CPU=%d）", n, runtime.NumCPU())
	}
}

func TestNormalizeSubjects(t *testing.T) {
	cases := []struct {
		name string
		in   []string
		want []string
	}{
		{"空输入保持空", nil, []string{}},
		{"单个科目", []string{"财务管理"}, []string{"财务管理"}},
		{"逗号分隔", []string{"财务管理,跨境电子商务"}, []string{"财务管理", "跨境电子商务"}},
		{"重复传入去重", []string{"财务管理", "财务管理"}, []string{"财务管理"}},
		{"逗号与重复混合", []string{"A,B", "B", " C "}, []string{"A", "B", "C"}},
		{"空白项被丢弃", []string{"", "  ", "A,"}, []string{"A"}},
	}

	for _, c := range cases {
		got := normalizeSubjects(c.in)
		if len(got) != len(c.want) {
			t.Errorf("%s: normalizeSubjects(%v) = %v, want %v", c.name, c.in, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s: normalizeSubjects(%v) = %v, want %v", c.name, c.in, got, c.want)
				break
			}
		}
	}
}

func TestNormalizeWorkers(t *testing.T) {
	auto := defaultWorkers()

	cases := []struct {
		name string
		in   int
		want int
	}{
		{"0 表示自动", 0, auto},
		{"负数同样按自动处理", -3, auto},
		{"1 原样保留", 1, 1},
		{"正常值 4 原样保留", 4, 4},
		{"上限 16 原样保留", maxWorkers, maxWorkers},
		{"超过上限被压到 16", 64, maxWorkers},
		{"超过上限 17 被压到 16", maxWorkers + 1, maxWorkers},
	}

	for _, c := range cases {
		if got := normalizeWorkers(c.in); got != c.want {
			t.Errorf("%s: normalizeWorkers(%d) = %d, want %d", c.name, c.in, got, c.want)
		}
	}
}
