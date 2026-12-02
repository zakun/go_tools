package models

import (
	"reflect"
	"sync"
	"testing"

	"gorm.io/gorm/schema"
)

// questionColumns 是 init_sql/db_tables_sql.sql 中 question 表的全部列。
// 模型字段与这张表必须严格一一对应：多一列会写入不存在的列，少一列会丢数据。
var questionColumns = []string{
	"id", "subject_key", "type", "question", "content", "option", "option_num",
	"options", "answer", "result", "analysis", "analyze", "status", "uid",
	"q_type", "addtime", "from",
}

func parseQuestionSchema(t *testing.T) *schema.Schema {
	t.Helper()
	s, err := schema.Parse(&Question{}, &sync.Map{}, schema.NamingStrategy{})
	if err != nil {
		t.Fatalf("解析 Question schema 失败: %v", err)
	}
	return s
}

func TestQuestionTableName(t *testing.T) {
	if got := (Question{}).TableName(); got != "question" {
		t.Fatalf("TableName() = %q, want %q", got, "question")
	}
}

func TestQuestionColumnsMatchTable(t *testing.T) {
	s := parseQuestionSchema(t)

	got := make(map[string]bool, len(s.DBNames))
	for _, name := range s.DBNames {
		if got[name] {
			t.Errorf("列 %q 被两个字段映射", name)
		}
		got[name] = true
	}

	for _, name := range questionColumns {
		if !got[name] {
			t.Errorf("表列 %q 没有对应的模型字段", name)
		}
		delete(got, name)
	}
	for name := range got {
		t.Errorf("模型多出表里不存在的列 %q", name)
	}
}

func TestQuestionSpecialColumnMapping(t *testing.T) {
	s := parseQuestionSchema(t)

	cases := map[string]string{
		"QuestionType": "type",     // 字段名与列名不同
		"Title":        "question", // 题干写在 question 列
		"ComeFrom":     "from",     // MySQL 保留字
		"Analysis":     "analysis", // 历史冗余双列，均保留
		"Analyze":      "analyze",
		"Addtime":      "addtime", // bigint Unix 秒
		"QType":        "q_type",
		"SubjectKey":   "subject_key",
	}
	for field, want := range cases {
		f := s.LookUpField(field)
		if f == nil {
			t.Errorf("字段 %s 不存在", field)
			continue
		}
		if f.DBName != want {
			t.Errorf("字段 %s 映射到 %q, want %q", field, f.DBName, want)
		}
	}
}

func TestQuestionPrimaryKey(t *testing.T) {
	s := parseQuestionSchema(t)

	if len(s.PrimaryFields) != 1 || s.PrimaryFields[0].DBName != "id" {
		t.Fatalf("主键应为单个 id 列, got %+v", s.PrimaryFields)
	}
	if !s.PrimaryFields[0].AutoIncrement {
		t.Error("id 未声明自增，批量写入会把 0 当成主键值")
	}
	// GORM 会把 uint64 的 DataType 归一为 "uint"，这里直接校验 Go 字段类型。
	if got := s.PrimaryFields[0].FieldType.Kind(); got != reflect.Uint64 {
		t.Errorf("id 类型 = %v, want uint64（对应 bigint unsigned）", got)
	}
}

func TestQuestionHasNoGormModelFields(t *testing.T) {
	s := parseQuestionSchema(t)

	// 表内没有这些列，嵌入 gorm.Model 会直接导致 INSERT 失败。
	for _, name := range []string{"created_at", "updated_at", "deleted_at"} {
		if f := s.FieldsByDBName[name]; f != nil {
			t.Errorf("模型出现表内不存在的列 %q", name)
		}
	}
}
