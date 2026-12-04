package import_question

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"zk/tools/database"
	"zk/tools/models"
	"zk/tools/xlsx"
)

var (
	ErrSubjectNotExist = errors.New("科目不存在")
	ErrInvalidQuestion = errors.New("试题格式不正确")
	CurrentFileData    FileData
)

type QuestionFile struct {
	Name   string
	FileNo int
	DBName string
	Uid    int
	Source string
}

type OptionItme struct {
	Key     string `json:"k"`
	Content string `json:"c"`
}

type FileData struct {
	SubjectKey string
	XFile      *QuestionFile
	Data       []models.Question
	Skipped    xlsx.RowErrors // 本文件中解析失败、已跳过的行
}

func NewQuestionFile(name, dbName string, uid int, source string) *QuestionFile {
	return &QuestionFile{
		Name:   name,
		DBName: dbName,
		Uid:    uid,
		Source: source,
	}
}

func (qf *QuestionFile) SetFileNo(num int) {
	qf.FileNo = num
}

func (qf *QuestionFile) HandleFile() (*FileData, error) {
	// 检查科目是否存在
	subjectKey, err := GetSubjectKey(qf.Name, qf.DBName)
	if errors.Is(err, ErrSubjectNotExist) {
		return nil, ErrSubjectNotExist
	}
	if err != nil {
		return nil, err
	}

	info := &FileData{
		SubjectKey: subjectKey,
		XFile:      qf,
		Data:       make([]models.Question, 0),
	}

	x := xlsx.NewXlsx(qf.Name, 2)
	if err := x.Process(excelProcess, info); err != nil {
		return nil, err
	}
	// 单行格式问题不影响文件其余内容，交给调用方汇总输出
	info.Skipped = x.RowErrors

	return info, nil
}

func GetSubjectKey(path, dbName string) (string, error) {
	basename := filepath.Base(path)
	name, _ := strings.CutSuffix(basename, ".xlsx")

	db := database.Db(dbName)
	type suject struct {
		Id   uint64
		Name string
		Skey string
	}
	var sub suject
	db.Table("subject").Select("id", "name", "`key` as skey").Where("name=?", name).First(&sub)

	if sub.Id == 0 {
		return "", fmt.Errorf("%w", ErrSubjectNotExist)
	}

	return sub.Skey, nil
}

func excelProcess(r []string, x *xlsx.Xlsx, params any) error {
	info := params.(*FileData)

	// Excel 末尾常有空行，直接跳过，不算错误
	isEmpty := true
	for _, c := range r {
		if strings.TrimSpace(c) != "" {
			isEmpty = false
			break
		}
	}
	if len(r) == 0 || isEmpty {
		return nil
	}

	qs, err := formatSingleQuestion(r, info.XFile.Uid, info.XFile.Source)
	if err != nil {
		return fmt.Errorf("%w, current file: %v, current line: %v", err, x.Name, x.CurrentRowNo)
	}
	qs.SubjectKey = info.SubjectKey
	info.Data = append(info.Data, *qs)

	return nil
}

func formatSingleQuestion(r []string, uid int, source string) (*models.Question, error) {
	qs := &models.Question{}

	qs.ComeFrom = source
	qs.SubjectKey = ""
	qs.Status = 1
	qs.Uid = uid
	qs.Addtime = time.Now().Unix()

	qs.Title = r[0]
	qs.Content = r[0]

	// 题型处理
	switch r[1] {
	case "单选题":
		qs.QuestionType = 1
		qs.QType = 33
	case "多选题":
		qs.QuestionType = 2
		qs.QType = 34
	case "判断题":
		qs.QuestionType = 3
		qs.QType = 28
	}

	if qs.QuestionType == 0 || len(r) < 15 {
		return nil, fmt.Errorf("%w, raw line: %v, len: %d", ErrInvalidQuestion, r, len(r))
	}

	// 选项处理
	sOptions := make([]string, 0, 4)
	sItem := make([]OptionItme, 0, 4)
	ascii := 65
	for _, op := range r[3:14] {
		if op != "" {
			sOptions = append(sOptions, op)
			sItem = append(sItem, OptionItme{
				Key:     fmt.Sprintf("%c", ascii),
				Content: op,
			})
			ascii++
		}
	}

	if qs.QuestionType == 3 {
		qs.Option = strings.Join(sOptions, "|")
		qs.OptionNum = len(sOptions)
		tmp := []OptionItme{
			{
				Key:     "t",
				Content: "正确",
			},
			{
				Key:     "f",
				Content: "错误",
			},
		}
		soptions, _ := json.Marshal(&tmp)
		qs.Options = string(soptions)

	} else {
		qs.Option = strings.Join(sOptions, "\n")
		qs.OptionNum = len(sOptions)
		soptions, _ := json.Marshal(sItem)
		qs.Options = string(soptions)
	}

	// 答案处理
	answer := r[14]
	qs.Answer = answer
	// 判断题
	if answer != "" && qs.QuestionType == 3 {
		if answer == "正确" {
			qs.Answer = `["t"]`
			qs.Result = "1"
		} else if answer == "错误" {
			qs.Answer = `["f"]`
			qs.Result = "0"
		}
	}
	// 单选多选
	if answer != "" && (qs.QuestionType == 1 || qs.QuestionType == 2) {
		az := "A,B,C,D,E,F,G,H,I,J,K,L,M,N,O,P,Q,R,S,T,U,V,W,X,Y,Z"
		sAz := strings.Split(az, ",")
		sAnswer := strings.Split(answer, ",")

		arrIndex := make([]string, 0)
		for _, av := range sAnswer {
			ai := slices.Index(sAz, av)
			if ai != -1 {
				arrIndex = append(arrIndex, strconv.Itoa(ai+1))
			}
		}
		if len(arrIndex) > 0 {
			jAnswer, _ := json.Marshal(&sAnswer)
			qs.Answer = string(jAnswer)
			qs.Result = strings.Join(arrIndex, ",")
		}
	}

	return qs, nil
}

// BatchInsertData 按 batch 大小分批写入 question 表，返回实际写入条数
func BatchInsertData(qs []models.Question, size int, dbName string) (int64, error) {
	if len(qs) == 0 {
		return 0, nil
	}
	if size <= 0 {
		size = 100
	}

	db := database.Db(dbName)

	result := db.Table("question").CreateInBatches(qs, size)
	if result.Error != nil {
		return result.RowsAffected, fmt.Errorf("写入 question 失败: %w", result.Error)
	}

	return result.RowsAffected, nil
}

// CountImported 统计「同一 uid + 同一来源」的旧题条数，供 dry-run 预览「正式导入会删掉多少条」。
// subjectKeys 非空时只统计这些科目（对应 --subject 过滤后的导入范围）。
func CountImported(dbName string, uid int, source string, subjectKeys []string) (int64, error) {
	if source == "" {
		return 0, errors.New("统计旧题时来源(from)不能为空")
	}

	db := database.Db(dbName)
	query := db.Table("question").Where("`uid` = ? AND `from` = ?", uid, source)
	if len(subjectKeys) > 0 {
		query = query.Where("`subject_key` IN ?", subjectKeys)
	}

	var n int64
	if err := query.Count(&n).Error; err != nil {
		return 0, fmt.Errorf("统计旧题失败(uid=%d, from=%s): %w", uid, source, err)
	}

	return n, nil
}

// DeleteImported 删除「同一 uid + 同一来源」的旧题，用于同一批数据反复导入时覆盖上一次结果。
// subjectKeys 非空时只删这些科目：只导入部分科目（--subject）时，不能把同批其它科目的旧题一起清掉。
func DeleteImported(dbName string, uid int, source string, subjectKeys []string) (int64, error) {
	if source == "" {
		return 0, errors.New("删除旧题时来源(from)不能为空，否则可能误删其它数据")
	}

	db := database.Db(dbName)

	// from 是 MySQL 保留字，必须加反引号
	sql := "DELETE FROM `question` WHERE `uid` = ? AND `from` = ?"
	args := []any{uid, source}
	if len(subjectKeys) > 0 {
		sql += " AND `subject_key` IN ?"
		args = append(args, subjectKeys)
	}

	result := db.Exec(sql, args...)
	if result.Error != nil {
		return result.RowsAffected, fmt.Errorf("删除旧题失败(uid=%d, from=%s): %w", uid, source, result.Error)
	}

	return result.RowsAffected, nil
}
