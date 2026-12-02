package models

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// noopConnPool 让 GORM 完成初始化但永远不会触碰网络：
// DryRun 模式只生成 SQL、不执行，因此这些方法都不会被调用。
type noopConnPool struct{}

func (noopConnPool) PrepareContext(context.Context, string) (*sql.Stmt, error) {
	return nil, nil
}
func (noopConnPool) ExecContext(context.Context, string, ...interface{}) (sql.Result, error) {
	return nil, nil
}
func (noopConnPool) QueryContext(context.Context, string, ...interface{}) (*sql.Rows, error) {
	return nil, nil
}
func (noopConnPool) QueryRowContext(context.Context, string, ...interface{}) *sql.Row {
	return nil
}

// TestQuestionInsertSQL 用 DryRun 校验批量写库时真正生成的 INSERT 列，
// 不连数据库、不执行 SQL。重点：自增 id 不应被写进 VALUES，
// 且 question/type/from 等易错的列都要出现。
func TestQuestionInsertSQL(t *testing.T) {
	db, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      noopConnPool{},
		SkipInitializeWithVersion: true,
	}), &gorm.Config{DryRun: true, DisableAutomaticPing: true})
	if err != nil {
		t.Fatalf("构造 DryRun 会话失败: %v", err)
	}

	q := Question{
		SubjectKey:   "math",
		QuestionType: 1,
		Title:        "1+1=?",
		Content:      "1+1=?",
		Answer:       `["A"]`,
		Analysis:     "解析A",
		Analyze:      "解析B",
		Addtime:      1733126400,
		ComeFrom:     "test-batch",
	}

	stmt := db.Table("question").Create(&q).Statement
	if stmt.Error != nil {
		t.Fatalf("DryRun 生成 SQL 失败: %v", stmt.Error)
	}
	sqlStr := stmt.SQL.String()
	if !strings.HasPrefix(strings.ToUpper(sqlStr), "INSERT INTO") {
		t.Fatalf("未生成 INSERT 语句: %s", sqlStr)
	}

	// 只取 INSERT INTO `question` ( ... ) 里的列清单，避免 VALUES 里的内容干扰判断。
	open := strings.Index(sqlStr, "(")
	close := strings.Index(sqlStr, ")")
	if open < 0 || close < 0 || close < open {
		t.Fatalf("无法解析列清单: %s", sqlStr)
	}
	columns := sqlStr[open+1 : close]

	for _, name := range []string{
		"`question`", "`type`", "`from`", "`subject_key`", "`addtime`",
		"`analysis`", "`analyze`", "`options`", "`answer`",
	} {
		if !strings.Contains(columns, name) {
			t.Errorf("INSERT 缺少列 %s: %s", name, columns)
		}
	}
	if strings.Contains(columns, "`id`") {
		t.Errorf("自增主键 id 不应出现在 INSERT 列中: %s", columns)
	}
	// DryRun 用 ? 占位，参数在 Vars 里；确认 from 的值确实被带上了。
	found := false
	for _, v := range stmt.Vars {
		if s, ok := v.(string); ok && s == "test-batch" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("绑定参数中缺少 from 的值: %v", stmt.Vars)
	}
}
