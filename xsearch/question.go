/*
 * @Author: qizk qizk@mail.open.com.cn
 * @Date: 2024-10-15 14:59:24
 * @LastEditors: qizk qizk@mail.open.com.cn
 * @LastEditTime: 2024-10-17 09:29:12
 * @FilePath: \zk_tools\xsearch\question.go
 * @Description: 这是默认设置,请设置`customMade`, 打开koroFileHeader查看配置 进行设置: https://github.com/OBKoro1/koro1FileHeader/wiki/%E9%85%8D%E7%BD%AE
 */
package xsearch

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"zk/tools/database"
	"zk/tools/logger"

	"gorm.io/gorm"
)

type Question struct {
	Id          int
	QuestionId  int
	Title       string
	OriginTitle string
	Answer      string
}

// getDB 返回指定配置段（db_default / db_kaopei / db_local ...）的连接。
//
// 懒加载与按库名缓存由 database.DbName 负责（内部 map + 互斥锁，已单测覆盖），
// 本包不再自己缓存：原先用 sync.Once 只能缓存「第一次传入的库名」，
// 后续传不同库名会被静默忽略、返回旧库连接。
func getDB(dbName string) *gorm.DB {
	return database.DbName(dbName)
}

// ErrQuestionNotFound 表示 x_question.question_id 在 question 表里查不到对应试题。
// 这类缺失属于数据缺陷，调用方应写空答案并记录，而不是中断整批处理。
var ErrQuestionNotFound = errors.New("question 表中找不到对应试题")

func Process(isAnswer bool, dbName string) error {
	conn := getDB(dbName)

	var results []Question
	var sum int
	updates := 0
	missing := 0

	result := conn.Table("x_question").FindInBatches(&results, 1000, func(tx *gorm.DB, batch int) error {

		sum = sum + len(results)
		for _, question := range results {
			id := question.Id
			if isAnswer {
				// 读答案与写回共用同一个 tx：同一连接、同一快照，避免读到另一时刻的数据
				rightAnswer, err := FindAnswer(tx, question)
				if err != nil {
					// 题库里查不到这道题属于数据缺陷，不该拖垮整批，也不该动它的 answer：
					// 只记录试题信息，留给人工补题后重跑；原有 answer 保持原样。
					if errors.Is(err, ErrQuestionNotFound) {
						missing++
						logger.Error("未找到答案，保留原 answer: x_question.id=%d, question_id=%d, title=%q", id, question.QuestionId, question.Title)
						continue
					}
					return fmt.Errorf("回填 id=%d 的答案失败: %w", id, err)
				}

				if r := tx.Table("x_question").Where("id=?", id).Update("answer", rightAnswer); r.Error != nil {
					return fmt.Errorf("更新 id=%d 的 answer 失败: %w", id, r.Error)
				} else {
					updates += int(r.RowsAffected)
				}
			} else {
				title := question.OriginTitle
				id := question.Id
				title = TrimHtmlTags(title)
				title = Replace(title)
				title = strings.ToUpper(title)

				if r := tx.Table("x_question").Where("id=?", id).Update("title", title); r.Error != nil {
					return fmt.Errorf("更新 id=%d 的 title 失败: %w", id, r.Error)
				} else {
					updates += int(r.RowsAffected)
				}
			}

		}

		logger.Info("%v#, total record: %v ", batch, sum)
		return nil
	})

	// 这里必须检查：x_question 表不存在与「表为空」都表现为 0 行，
	// 不检查错误的话会把「表不存在」当成「没有数据」静默跳过。
	if result.Error != nil {
		return fmt.Errorf("遍历 x_question 失败: %w", result.Error)
	}

	if isAnswer {
		logger.Info("affacted rows: %v, 未找到答案: %v", updates, missing)
	} else {
		logger.Info("affacted rows: %v", updates)
	}

	return nil
}

// replaceRule 一条题干清洗规则：顺序敏感，按切片顺序依次执行
type replaceRule struct {
	pattern     string
	replacement string
	re          *regexp.Regexp
}

// replaceRules 是唯一一份规则表（原先是 sPattern 切片 + patterns map 两处维护同一批正则，改一处容易漏另一处）。
//
// 同时修正了原字符类的笔误：`[一|二|...]`、`[\s| |　]` 这类写法把 `|` 当成了字面量，
// 会误删题干里的竖线；这里改为正确的字符类 / 非捕获分组。
var replaceRules = buildReplaceRules([]struct{ pattern, replacement string }{
	{`\r?\n`, ""},
	{`^[一二三四五六七八九十]+、*`, ""},
	{`（`, "("},
	{`）`, ")"},
	{`[“”]`, `"`},
	{`[。．]`, "."},
	{`：`, ":"},
	{`；`, ";"},
	{`，`, ","},
	{`？`, "?"},
	{`[\s\x{00a0}　]`, ""},
	{`[_]+`, "_"},
	{`[—]+`, "-"},
	{`^[（(][\dA-Za-z]+[）)]`, ""},
	{`^\d+\.`, ""},
	{`^\.`, ""},
	{`\(每小题\d+分,共\d+分\)`, ""},
	{`\(每小题\d+分\)`, ""},
	{`\(每题\d+分\)`, ""},
	{`^阅读理解:(?:选择|填空|判断|多选|简答|问答|简述)+题`, "阅读理解:"},
	{`[.()?_\-:]+$`, ""},
})

func buildReplaceRules(raw []struct{ pattern, replacement string }) []replaceRule {
	rules := make([]replaceRule, 0, len(raw))
	for _, r := range raw {
		rules = append(rules, replaceRule{
			pattern:     r.pattern,
			replacement: r.replacement,
			re:          regexp.MustCompile(r.pattern),
		})
	}

	return rules
}

func Replace(title string) string {
	for _, rule := range replaceRules {
		title = rule.re.ReplaceAllString(title, rule.replacement)
	}

	return title
}
func TrimHtmlTags(src string) string {
	//将HTML标签全转换成小写
	re, _ := regexp.Compile(`<[\S\s]+?>`)
	src = re.ReplaceAllStringFunc(src, strings.ToLower)
	//去除STYLE
	re, _ = regexp.Compile(`<style[\S\s]+?</style>`)
	src = re.ReplaceAllString(src, "")
	//去除SCRIPT
	re, _ = regexp.Compile(`<script[\S\s]+?</script>`)
	src = re.ReplaceAllString(src, "")
	//去除所有尖括号内的HTML代码，并换成换行符
	re, _ = regexp.Compile(`<[\S\s]+?\>`)
	src = re.ReplaceAllString(src, "")
	//去除连续的换行符
	re, _ = regexp.Compile(`\s{2,}`)
	src = re.ReplaceAllString(src, "")
	return strings.TrimSpace(src)
}

// questionInfo 回填答案时用到的 question 表字段
type questionInfo struct {
	Id       int
	Type     int
	Option   string
	Options  string
	Answer   string
	Result   string
	Analysis string
}

// OptionsItem 选项 JSON 元素：{"k":"A","c":"选项内容"}
type OptionsItem struct {
	K string
	C string
}

// FindAnswer 按 question_id 读出 question 表里的答案，并还原成可读文本。
//
// tx 必须是调用方正在使用的那条会话/事务：原先这里内部再取一条连接（getDB），
// 与 Process 写回 x_question 的 tx 不在同一条连接/快照上，期间若有写入会读到新旧混杂的答案。
// 同时把原先被忽略的查询错误返回给调用方，缺题不再静默产出空答案。
func FindAnswer(tx *gorm.DB, xquestion Question) (string, error) {
	var qi questionInfo

	if err := tx.Table("question").Where("id=?", xquestion.QuestionId).First(&qi).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", fmt.Errorf("%w: question_id=%d", ErrQuestionNotFound, xquestion.QuestionId)
		}
		return "", fmt.Errorf("读取 question.id=%d 失败: %w", xquestion.QuestionId, err)
	}

	return answerText(qi), nil
}

// answerText 把 question 表字段还原成可读答案，纯函数，便于单测
func answerText(qi questionInfo) string {
	switch qi.Type {
	case 1, 2:
		var oi []OptionsItem
		var ai []string
		json.Unmarshal([]byte(qi.Options), &oi)
		json.Unmarshal([]byte(qi.Answer), &ai)

		s1 := make([]string, 0, len(oi))
		for _, ov := range oi {
			if slices.Contains(ai, ov.K) {
				s1 = append(s1, ov.C)
			}
		}

		return strings.Join(s1, ",")
	case 3:
		if qi.Result == "1" {
			return "正确"
		}
		return "错误"
	case 5:
		return strings.ReplaceAll(qi.Option, "\n", ",")
	default:
		return qi.Analysis
	}
}
