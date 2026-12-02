/*
 * @Author: qizk qizk@mail.open.com.cn
 * @Date: 2024-08-29 16:22:14
 * @LastEditors: qizk qizk@lenovo.home.cn
 * @LastEditTime: 2026-12-01 21:55:00
 * @FilePath: \helloworld\zds\question_process.go
 * @Description: 职导狮导题：按科目 Excel 导入题目，按 uid + from 覆盖上一次同批导入的数据
 */
package import_question

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"time"
	"zk/tools/common"
	"zk/tools/logger"
)

var (
	CResult = make(chan FileData, 1)
)

// Options 导题参数
type Options struct {
	DBName string // my.ini 配置段名
	Dir    string // 存放科目 Excel 的目录
	Uid    int    // 写入 question.uid，同时作为旧题识别条件之一
	Source string // 写入 question.from，同时作为旧题识别条件之一
	Batch  int    // 分批写入条数
	DryRun bool   // 只解析校验并报告，不删除旧题、不写入
}

// 职导狮导题，导题前删除「同一 uid + 同一 from」的旧题
type CMD_ZDS_QSP struct {
	Name string
	Options
}

func NewCMD_ZDS_QSP(name string, opt Options) *CMD_ZDS_QSP {
	return &CMD_ZDS_QSP{
		Name:    name,
		Options: opt,
	}
}

func (c CMD_ZDS_QSP) GetName() string {
	return c.Name
}

func (c CMD_ZDS_QSP) Run() error {
	opt := c.Options
	if opt.Dir == "" {
		opt.Dir = "./runtime/xlsx"
	}
	if opt.Batch <= 0 {
		opt.Batch = 100
	}
	if opt.Source == "" {
		return errors.New("来源(from)不能为空：它和 uid 一起决定哪些旧题会被覆盖")
	}

	starttime := time.Now()
	common.Info("===startime %v===", starttime.Format("2006-01-02 15:04:05"))
	common.Info("===db: %v, workdir: %v, uid: %v, from: %v, batch: %v===", opt.DBName, opt.Dir, opt.Uid, opt.Source, opt.Batch)

	dryRun := opt.DryRun
	if dryRun {
		logger.InfoAndShow("dry-run 模式：只解析并校验，不删除旧题、不写入 question 表")
	}

	walkErr := make(chan error, 1)

	go func() {
		defer close(CResult)

		no := 0
		err := filepath.WalkDir(opt.Dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}

			if filepath.Ext(path) != ".xlsx" {
				return nil
			}

			no++
			qf := NewQuestionFile(path, opt.DBName, opt.Uid, opt.Source)
			qf.SetFileNo(no)

			info, err := qf.HandleFile()
			if err != nil {
				if errors.Is(err, ErrSubjectNotExist) {
					logger.ErrorAndShow("%v, file: %v", err, d.Name())
					return nil
				}
				return err
			}

			if info != nil {
				CResult <- *info
			}
			return nil
		})

		walkErr <- err
	}()

	var (
		deleted      bool
		totalRead    int
		totalWritten int
		totalSkipped int
		skipSamples  []string
		failures     []string
		fatalErr     error
	)

	// dry-run：写库动作全部跳过，但先把「会被删掉多少旧题」查出来告诉使用者
	if dryRun {
		if n, err := CountImported(opt.DBName, opt.Uid, opt.Source); err != nil {
			logger.ErrorAndShow("dry-run 统计待删除旧题失败（仅提示，不影响解析）: %v", err)
		} else {
			logger.InfoAndShow("dry-run: 正式导入将删除旧题 %d 条 (uid=%d, from=%s)", n, opt.Uid, opt.Source)
		}
	}

	for result := range CResult {
		totalRead += len(result.Data)

		// 行级错误不中断，但必须让使用者看见：逐文件提示 + 末尾汇总
		if len(result.Skipped) > 0 {
			totalSkipped += len(result.Skipped)
			logger.ErrorAndShow("跳过 %d 行 %v: %v", len(result.Skipped), result.XFile.Name, result.Skipped)
			for i, rowErr := range result.Skipped {
				if i >= 3 {
					break
				}
				skipSamples = append(skipSamples, fmt.Sprintf("%s %v", filepath.Base(result.XFile.Name), rowErr))
			}
		}

		// 解析全部失败时不删旧数据：确实有数据要写时才删一次
		if !dryRun && !deleted && fatalErr == nil {
			n, err := DeleteImported(opt.DBName, opt.Uid, opt.Source)
			if err != nil {
				fatalErr = err
				logger.ErrorAndShow("删除旧题失败，本次不再写入: %v", err)
			} else {
				deleted = true
				logger.InfoAndShow("已删除旧题 %d 条 (uid=%d, from=%s)", n, opt.Uid, opt.Source)
			}
		}

		if dryRun {
			totalWritten += len(result.Data)
			common.Info("%d#, 科目：%s, 文件：%s, 解析：%d, 预计写入：%d", result.XFile.FileNo, result.SubjectKey, result.XFile.Name, len(result.Data), len(result.Data))
			continue
		}

		if fatalErr != nil {
			continue
		}

		written, err := BatchInsertData(result.Data, opt.Batch, opt.DBName)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%v: %v", result.XFile.Name, err))
			logger.ErrorAndShow("写入失败 %v: %v", result.XFile.Name, err)
			continue
		}
		totalWritten += int(written)

		common.Info("%d#, 科目：%s, 文件：%s, 解析：%d, 写入：%d", result.XFile.FileNo, result.SubjectKey, result.XFile.Name, len(result.Data), written)
	}

	endtime := time.Now()
	common.Info("===endime %v===", endtime.Format("2006-01-02 15:04:05"))
	common.Info("===total cost: %v seconds===", endtime.Sub(starttime).Seconds())
	if dryRun {
		logger.InfoAndShow("dry-run 合计 解析：%d, 预计写入：%d, 跳过行：%d, 失败文件：%d", totalRead, totalWritten, totalSkipped, len(failures))
	} else {
		common.Info("===合计 解析：%d, 写入：%d, 跳过行：%d, 失败文件：%d===", totalRead, totalWritten, totalSkipped, len(failures))
	}
	for _, s := range skipSamples {
		common.Info("===跳过示例: %v", s)
	}

	if fatalErr != nil {
		return fatalErr
	}

	if err := <-walkErr; err != nil {
		return fmt.Errorf("遍历目录失败: %w", err)
	}

	if len(failures) > 0 {
		return fmt.Errorf("%d 个文件写入失败，首个错误: %s", len(failures), failures[0])
	}

	return nil
}
