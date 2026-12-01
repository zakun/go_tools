package xlsx

import (
	"fmt"

	"github.com/xuri/excelize/v2"
)

// RowError 记录某一行处理失败的信息。行级错误不会中断整个文件的解析，
// 解析结束后可通过 Xlsx.RowErrors 统一汇总输出。
type RowError struct {
	RowNo int
	Err   error
}

func (e RowError) Error() string {
	return fmt.Sprintf("第 %d 行: %v", e.RowNo, e.Err)
}

// Err 汇总多行错误，便于一次性返回给调用方
type RowErrors []RowError

func (es RowErrors) Error() string {
	if len(es) == 0 {
		return ""
	}
	if len(es) == 1 {
		return es[0].Error()
	}
	return fmt.Sprintf("%s（共 %d 行）", es[0].Error(), len(es))
}

type Xlsx struct {
	Name         string
	StartRow     int
	CurrentRowNo int
	RowErrors    RowErrors // 解析过程中收集的行级错误
}

type RowHandler func([]string, *Xlsx, any) error

func NewXlsx(name string, startRow int) *Xlsx {
	return &Xlsx{
		Name:         name,
		StartRow:     startRow,
		CurrentRowNo: 0,
	}
}

// Process 逐行读取首个工作表并交给 rh 处理。
//
// 返回的 error 只表示「文件级」失败（打不开、取不到工作表、遍历中断）；
// 单行数据的问题（空行、字段不足、格式不对）记录到 RowErrors 后继续读下一行，
// 这样一行坏数据不会让整份文件（乃至整批 48 个文件）白跑。
func (x *Xlsx) Process(rh RowHandler, params any) error {
	f, err := excelize.OpenFile(x.Name)
	if err != nil {
		return fmt.Errorf("打开文件 %s 失败: %w", x.Name, err)
	}
	defer f.Close()

	sn := f.GetSheetName(0)
	rows, err := f.Rows(sn)
	if err != nil {
		return fmt.Errorf("读取工作表 %s 失败: %w", x.Name, err)
	}

	rn := 0
	for rows.Next() {
		rn++
		x.CurrentRowNo = rn
		if rn < x.StartRow {
			continue
		}

		cols, err := rows.Columns()
		if err != nil {
			x.RowErrors = append(x.RowErrors, RowError{RowNo: rn, Err: err})
			continue
		}

		if err := rh(cols, x, params); err != nil {
			x.RowErrors = append(x.RowErrors, RowError{RowNo: rn, Err: err})
		}
	}

	if err := rows.Close(); err != nil {
		return fmt.Errorf("关闭工作表 %s 失败: %w", x.Name, err)
	}

	return nil
}
