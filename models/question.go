/*
 * @Author: qizk qizk@mail.open.com.cn
 * @Date: 2024-08-30 15:28:08
 * @LastEditors: qizk qizk@mail.open.com.cn
 * @LastEditTime: 2024-09-02 15:07:53
 * @FilePath: \helloworld\common\question.go
 * @Description: 这是默认设置,请设置`customMade`, 打开koroFileHeader查看配置 进行设置: https://github.com/OBKoro1/koro1FileHeader/wiki/%E9%85%8D%E7%BD%AE
 */
package models

// Question 对应 question 表，列定义见 init_sql/db_tables_sql.sql。
// 字段名与列名并非都是驼峰对应关系（question/type/from 等），因此逐字段显式声明 column，
// 不依赖 GORM 默认命名策略，避免以后改字段名时静默写错列。
//
// 以下三项是历史约定，确认保留，不做「现代化」改造：
//   - analysis / analyze 为历史冗余双列，两列都保留；
//   - addtime 为 bigint 存的 Unix 秒，表内没有 created_at/updated_at/deleted_at，
//     因此不嵌入 gorm.Model，时间字段也不改成 time.Time；
//   - from 是 MySQL 保留字，保持 ComeFrom + column:from 的写法。
type Question struct {
	Id           uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	SubjectKey   string `gorm:"column:subject_key"`
	QuestionType int    `gorm:"column:type"`
	Title        string `gorm:"column:question"`
	Content      string `gorm:"column:content"`
	Option       string `gorm:"column:option"`
	OptionNum    int    `gorm:"column:option_num"`
	Options      string `gorm:"column:options"`
	Answer       string `gorm:"column:answer"`
	Result       string `gorm:"column:result"`
	Analysis     string `gorm:"column:analysis"`
	Analyze      string `gorm:"column:analyze"`
	Status       int    `gorm:"column:status"`
	Uid          int    `gorm:"column:uid"`
	QType        int    `gorm:"column:q_type"`
	Addtime      int64  `gorm:"column:addtime"`
	ComeFrom     string `gorm:"column:from"`
}

func (Question) TableName() string {
	return "question"
}
