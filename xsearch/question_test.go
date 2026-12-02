package xsearch

import "testing"

const sampleOptions = `[{"k":"A","c":"红"},{"k":"B","c":"绿"},{"k":"C","c":"蓝"}]`

func TestAnswerText(t *testing.T) {
	cases := []struct {
		name string
		qi   questionInfo
		want string
	}{
		{
			name: "单选按选项键取内容",
			qi:   questionInfo{Type: 1, Options: sampleOptions, Answer: `["B"]`},
			want: "绿",
		},
		{
			name: "多选按顺序拼接",
			qi:   questionInfo{Type: 2, Options: sampleOptions, Answer: `["A","C"]`},
			want: "红,蓝",
		},
		{
			name: "判断题 result=1",
			qi:   questionInfo{Type: 3, Result: "1"},
			want: "正确",
		},
		{
			name: "判断题 result=0",
			qi:   questionInfo{Type: 3, Result: "0"},
			want: "错误",
		},
		{
			name: "判断题 result 为空按错误处理",
			qi:   questionInfo{Type: 3},
			want: "错误",
		},
		{
			name: "填空题换行转逗号",
			qi:   questionInfo{Type: 5, Option: "甲\n乙"},
			want: "甲,乙",
		},
		{
			name: "其它题型取 analysis",
			qi:   questionInfo{Type: 9, Analysis: "参考解析"},
			want: "参考解析",
		},
		{
			name: "答案键在选项里不存在",
			qi:   questionInfo{Type: 1, Options: sampleOptions, Answer: `["Z"]`},
			want: "",
		},
		{
			name: "选项 JSON 损坏不 panic",
			qi:   questionInfo{Type: 2, Options: "not---json", Answer: `["A"]`},
			want: "",
		},
	}

	for _, c := range cases {
		if got := answerText(c.qi); got != c.want {
			t.Errorf("%s: answerText() = %q, 期望 %q", c.name, got, c.want)
		}
	}
}


func TestTrimHtmlTags(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"普通标签", "<p>Hello <b>World</b></p>", "Hello World"},
		{"下标标签", "H<sub>2</sub>O", "H2O"},
		{"大写标签", "<DIV>题干</DIV>", "题干"},
		{"style 整段移除", "<style>p{color:red}</style>题干", "题干"},
		{"script 整段移除", "<script>alert(1)</script>题干", "题干"},
		{"连续空白压缩", "<div>题干\n\n  内容</div>", "题干内容"},
		{"首尾空白", "  题干  ", "题干"},
		{"纯文本不变", "没有任何标签", "没有任何标签"},
	}

	for _, c := range cases {
		if got := TrimHtmlTags(c.src); got != c.want {
			t.Errorf("%s: TrimHtmlTags(%q) = %q, 期望 %q", c.name, c.src, got, c.want)
		}
	}
}

func TestReplace(t *testing.T) {
	cases := []struct {
		name  string
		title string
		want  string
	}{
		{"中文序号前缀", "十二、题干内容", "题干内容"},
		{"换行合并", "第一行\n第二行", "第一行第二行"},
		{"全角标点转半角", "（甲）：乙；丙，丁", "(甲):乙;丙,丁"},
		{"数字括号前缀", "（1）题干内容", "题干内容"},
		{"阿拉伯数字点前缀", "1.题干内容", "题干内容"},
		{"全角空格", "题干　内容", "题干内容"},
		{"下划线合并", "填____空", "填_空"},
		{"破折号合并", "甲——乙", "甲-乙"},
		{"引号转义", "“甲”", `"甲"`},
		// 以下为规则表合并时修掉的字符类笔误，属于回归用例
		{"竖线不被吞", "甲|乙", "甲|乙"},
		{"开头竖线保留", "|甲", "|甲"},
		{"中文序号十字", "十、题干", "题干"},
		{"不间断空格", "甲\u00a0乙", "甲乙"},
		{"阅读理解题型前缀", "阅读理解:选择题题干", "阅读理解:题干"},
		{"尾部问号", "题干?", "题干"},
		{"尾部连续标点一次剥离", `题干(1)?`, "题干(1"},
	}

	for _, c := range cases {
		if got := Replace(c.title); got != c.want {
			t.Errorf("%s: Replace(%q) = %q, 期望 %q", c.name, c.title, got, c.want)
		}
	}
}
