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
