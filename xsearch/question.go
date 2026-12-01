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
	"fmt"
	"regexp"
	"slices"
	"strings"
	"zk/tools/common"
	"zk/tools/database"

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

func Process(isAnswer bool, dbName string) error {
	conn := getDB(dbName)

	var results []Question
	var sum int
	updates := 0

	result := conn.Table("x_question").FindInBatches(&results, 1000, func(tx *gorm.DB, batch int) error {

		sum = sum + len(results)
		for _, question := range results {
			id := question.Id
			if isAnswer {
				rightAnser := FindAnswer(question, dbName)
				// logger.Info("==rightAnswer==: %v", rightAnser)

				if r := tx.Table("x_question").Where("id=?", id).Update("answer", rightAnser); r.Error != nil {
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

		common.Info("%v#, total record: %v ", batch, sum)
		return nil
	})

	// 这里必须检查：x_question 表不存在与「表为空」都表现为 0 行，
	// 不检查错误的话会把「表不存在」当成「没有数据」静默跳过。
	if result.Error != nil {
		return fmt.Errorf("遍历 x_question 失败: %w", result.Error)
	}

	common.Info("affacted rows: %v", updates)

	return nil
}

func Replace(title string) string {

	sPattern := []string{
		`\r?\n`,
		`^[一|二|三|四|五|六|七|八|九|十]+、*`,
		`（`,
		`）`,
		`[“|”]`,
		`[。|．]`,
		`：`,
		`；`,
		`，`,
		`？`,
		`[\s| |　]`,
		`[_]+`,
		`[—]+`,
		`^[（|\(][\d|A-Z|a-z]+[）|\)]`,
		`^\d+\.`,
		`^\.`,
		`\(每小题\d+分,共\d+分\)`,
		`\(每小题\d+分\)`,
		`\(每题\d+分\)`,
		`^阅读理解:[选择|填空|判断|多选|简答|问答|简述]+题`,
		`[\.\(\)|\.|\(\)\.|\?|_|-|:]+$`,
	}

	patterns := map[string]string{
		`\r?\n`: "",
		`^[一|二|三|四|五|六|七|八|九|十]+、*`: "",
		`（`:                          "(",
		`）`:                          ")",
		`[“|”]`:                      "\"",
		`[。|．]`:                      ".",
		`：`:                          ":",
		`；`:                          ";",
		`，`:                          ",",
		`？`:                          "?",
		`[\s| |　]`:                   "",
		`[_]+`:                       "_",
		`[—]+`:                       "-",
		`^[（|\(][\d|A-Z|a-z]+[）|\)]`: "",
		`^\d+\.`:                     "",
		`^\.`:                        "",
		`\(每小题\d+分,共\d+分\)`:          "",
		`\(每小题\d+分\)`:                "",
		`\(每题\d+分\)`:                 "",
		`^阅读理解:[选择|填空|判断|多选|简答|问答|简述]+题`: "阅读理解:",
		`[\.\(\)|\.|\(\)\.|\?|_|-|:]+$`:  "",
	}

	for _, key := range sPattern {
		reg := regexp.MustCompile(key)

		// common.Info("reg: %v", key)
		// common.Info("==o: %v", title)
		title = reg.ReplaceAllString(title, patterns[key])
		// common.Info("==n: %v", title)
		// common.Info(">>>>>>>>>>")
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

func FindAnswer(xquestion Question, dbName string) string {
	qid := xquestion.QuestionId

	type QuestionInfo struct {
		Id       int
		Type     int
		Option   string
		Options  string
		Answer   string
		Result   string
		Analysis string
	}
	var qi QuestionInfo

	db := getDB(dbName)
	db.Table("question").Where("id=?", qid).First(&qi)

	type OptionsItem struct {
		K string
		C string
	}

	var rightAnser = ""
	switch qi.Type {
	case 1:
		fallthrough
	case 2:
		var oi []OptionsItem
		var ai []string

		json.Unmarshal([]byte(qi.Options), &oi)
		json.Unmarshal([]byte(qi.Answer), &ai)
		// logger.Info("info: %v", qi)
		// logger.Info("==oi==: %+v", oi)
		// logger.Info("==ai==: %+v", ai)
		s1 := make([]string, 0)
		for _, ov := range oi {
			if slices.Contains(ai, ov.K) {
				s1 = append(s1, ov.C)
			}
		}

		rightAnser = strings.Join(s1, ",")
	case 3:
		// logger.Info("判断题")
		rightAnser = "错误"
		if qi.Result == "1" {
			rightAnser = "正确"
		}
	case 5:
		// logger.Info("填空题")
		rightAnser = strings.ReplaceAll(qi.Option, "\n", ",")
	default:
		// logger.Info("简答题")
		rightAnser = qi.Analysis
	}

	return rightAnser
}
