package import_question

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

// newRow 构造一行真实 Excel 行（15 列）：
// r[0] 题干、r[1] 题型、r[2] 空列、r[3:14] 选项（11 个坑位）、r[14] 答案
func newRow(title, qtype string, options []string, answer string) []string {
	r := make([]string, 15)
	r[0] = title
	r[1] = qtype
	for i := 0; i < len(options) && i < 11; i++ {
		r[3+i] = options[i]
	}
	r[14] = answer
	return r
}

// TestFormatSingleQuestionSingleChoice 单选：选项按换行拼接、答案转 JSON、Result 存选项序号
func TestFormatSingleQuestionSingleChoice(t *testing.T) {
	r := newRow("下列哪个是红色", "单选题", []string{"红", "绿", "蓝", "黄"}, "A")

	q, err := formatSingleQuestion(r, 36, "zk-test")
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}

	if q.QuestionType != 1 || q.QType != 33 {
		t.Fatalf("题型映射错误: type=%d qtype=%d", q.QuestionType, q.QType)
	}
	if q.Title != "下列哪个是红色" {
		t.Fatalf("题干错误: %q", q.Title)
	}
	if q.OptionNum != 4 {
		t.Fatalf("选项数错误: %d", q.OptionNum)
	}
	if want := "红\n绿\n蓝\n黄"; q.Option != want {
		t.Fatalf("Option 应为 %q，实际 %q", want, q.Option)
	}
	if q.Answer != `["A"]` {
		t.Fatalf("Answer 应为 [\"A\"]，实际 %s", q.Answer)
	}
	if q.Result != "1" {
		t.Fatalf("Result 应为 1，实际 %s", q.Result)
	}
	if q.Uid != 36 || q.ComeFrom != "zk-test" || q.Status != 1 {
		t.Fatalf("uid/from/status 错误: %d/%s/%d", q.Uid, q.ComeFrom, q.Status)
	}

	var items []OptionItme
	if err := json.Unmarshal([]byte(q.Options), &items); err != nil {
		t.Fatalf("Options 不是合法 JSON: %v, %s", err, q.Options)
	}
	want := []OptionItme{{"A", "红"}, {"B", "绿"}, {"C", "蓝"}, {"D", "黄"}}
	if !reflect.DeepEqual(items, want) {
		t.Fatalf("Options 错误: %+v", items)
	}
}

// TestFormatSingleQuestionMultiChoice 多选：答案多个字母 → JSON 数组 + 序号串
func TestFormatSingleQuestionMultiChoice(t *testing.T) {
	r := newRow("选出所有偶数", "多选题", []string{"1", "2", "3", "4"}, "B,D")

	q, err := formatSingleQuestion(r, 36, "zk-test")
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}

	if q.QuestionType != 2 || q.QType != 34 {
		t.Fatalf("题型映射错误: type=%d qtype=%d", q.QuestionType, q.QType)
	}
	if q.Answer != `["B","D"]` {
		t.Fatalf("Answer 应为 [\"B\",\"D\"]，实际 %s", q.Answer)
	}
	if q.Result != "2,4" {
		t.Fatalf("Result 应为 2,4，实际 %s", q.Result)
	}
}

// TestFormatSingleQuestionJudge 判断：选项固定为 正确/错误，答案转 t/f
func TestFormatSingleQuestionJudge(t *testing.T) {
	cases := []struct {
		answer     string
		wantAnswer string
		wantResult string
	}{
		{"正确", `["t"]`, "1"},
		{"错误", `["f"]`, "0"},
		{"", "", ""},
	}

	for _, c := range cases {
		r := newRow("地球是圆的", "判断题", []string{"正确", "错误"}, c.answer)

		q, err := formatSingleQuestion(r, 36, "zk-test")
		if err != nil {
			t.Fatalf("[%s] 不应报错: %v", c.answer, err)
		}
		if q.QuestionType != 3 || q.QType != 28 {
			t.Fatalf("[%s] 题型映射错误: type=%d qtype=%d", c.answer, q.QuestionType, q.QType)
		}
		if want := "正确|错误"; q.Option != want {
			t.Fatalf("[%s] Option 应为 %q，实际 %q", c.answer, want, q.Option)
		}
		if want := `[{"k":"t","c":"正确"},{"k":"f","c":"错误"}]`; q.Options != want {
			t.Fatalf("[%s] Options 应为 %s，实际 %s", c.answer, want, q.Options)
		}
		if q.Answer != c.wantAnswer {
			t.Fatalf("[%s] Answer 应为 %q，实际 %q", c.answer, c.wantAnswer, q.Answer)
		}
		if q.Result != c.wantResult {
			t.Fatalf("[%s] Result 应为 %q，实际 %q", c.answer, c.wantResult, q.Result)
		}
	}
}

// TestFormatSingleQuestionSkipsEmptyOption 选项中间留空时，只收非空项，字母编号必须连续
func TestFormatSingleQuestionSkipsEmptyOption(t *testing.T) {
	r := newRow("填空式单选", "单选题", []string{"甲", "", "丙"}, "B")

	q, err := formatSingleQuestion(r, 36, "zk-test")
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if q.OptionNum != 2 {
		t.Fatalf("空选项应被跳过，期望 2 项，实际 %d", q.OptionNum)
	}
	if want := "甲\n丙"; q.Option != want {
		t.Fatalf("Option 应为 %q，实际 %q", want, q.Option)
	}
	var items []OptionItme
	if err := json.Unmarshal([]byte(q.Options), &items); err != nil {
		t.Fatalf("Options 不是合法 JSON: %v", err)
	}
	if want := []OptionItme{{"A", "甲"}, {"B", "丙"}}; !reflect.DeepEqual(items, want) {
		t.Fatalf("编号应连续为 A/B，实际 %+v", items)
	}
}

// TestFormatSingleQuestionRejectsUnknownType 未知题型必须返回 ErrInvalidQuestion，而不是写一条脏数据
func TestFormatSingleQuestionRejectsUnknownType(t *testing.T) {
	r := newRow("题干", "论述题", []string{"甲"}, "A")

	_, err := formatSingleQuestion(r, 36, "zk-test")
	if !errors.Is(err, ErrInvalidQuestion) {
		t.Fatalf("期望 ErrInvalidQuestion，实际 %v", err)
	}
}

// TestFormatSingleQuestionRejectsShortRow 列数不足 15 时必须报错，避免 r[14] 越界
func TestFormatSingleQuestionRejectsShortRow(t *testing.T) {
	r := make([]string, 12)
	r[0] = "题干"
	r[1] = "单选题"

	_, err := formatSingleQuestion(r, 36, "zk-test")
	if !errors.Is(err, ErrInvalidQuestion) {
		t.Fatalf("期望 ErrInvalidQuestion，实际 %v", err)
	}
}

// TestBatchInsertDataEmptyNoop 空数据不应触库
func TestBatchInsertDataEmptyNoop(t *testing.T) {
	n, err := BatchInsertData(nil, 100, "db_not_exist")
	if err != nil {
		t.Fatalf("空数据不应报错: %v", err)
	}
	if n != 0 {
		t.Fatalf("空数据写入条数应为 0，实际 %d", n)
	}
}
