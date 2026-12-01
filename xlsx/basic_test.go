package xlsx

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"
)

// 一行格式错误只应记录到 RowErrors，其余行必须继续解析
func TestProcessSkipsBadRowsAndContinues(t *testing.T) {
	f := excelize.NewFile()
	sheet := f.GetSheetName(0)

	rows := [][]any{
		{"题干", "题型"}, // 表头，StartRow=2 会跳过
		{"Q1", "单选题"},
		{"Q2"}, // 数据不足，handler 视为坏行
		{"Q3", "单选题"},
		{"Q4", "单选题"},
	}
	for i, r := range rows {
		cell, err := excelize.CoordinatesToCellName(1, i+1)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.SetSheetRow(sheet, cell, &r); err != nil {
			t.Fatal(err)
		}
	}

	path := filepath.Join(t.TempDir(), "sample.xlsx")
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	var got []string
	handler := func(r []string, x *Xlsx, params any) error {
		if len(r) < 2 {
			return errors.New("列数不足")
		}
		got = append(got, r[0])
		return nil
	}

	x := NewXlsx(path, 2)
	if err := x.Process(handler, nil); err != nil {
		t.Fatalf("文件级不应报错，实际: %v", err)
	}

	want := []string{"Q1", "Q3", "Q4"}
	if len(got) != len(want) {
		t.Fatalf("应解析 %d 行，实际 %d 行: %v", len(want), len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 条应为 %s，实际 %s", i+1, want[i], got[i])
		}
	}

	if len(x.RowErrors) != 1 {
		t.Fatalf("应有 1 条行级错误，实际 %d 条: %v", len(x.RowErrors), x.RowErrors)
	}
	if x.RowErrors[0].RowNo != 3 {
		t.Fatalf("错误行号应为 3，实际 %d", x.RowErrors[0].RowNo)
	}
}

func TestProcessReturnsFileLevelError(t *testing.T) {
	x := NewXlsx(filepath.Join(t.TempDir(), "not-exist.xlsx"), 2)

	err := x.Process(func([]string, *Xlsx, any) error { return nil }, nil)
	if err == nil {
		t.Fatal("打开不存在的文件应返回错误")
	}
}
