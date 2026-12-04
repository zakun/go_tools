/*
 * @Author: qizk qizk@mail.open.com.cn
 * @Date: 2024-08-29 16:22:14
 * @LastEditors: qizk qizk@lenovo.home.cn
 * @LastEditTime: 2026-12-03 10:20:00
 * @FilePath: \helloworld\zds\question_process.go
 * @Description: 职导狮导题：按科目 Excel 导入题目，按 uid + from 覆盖上一次同批导入的数据
 */
package import_question

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"zk/tools/logger"
)

// maxWorkers 解析并发上限：再多也没有收益，还会挤占数据库连接池
const maxWorkers = 16

// Options 导题参数
type Options struct {
	DBName   string   // my.ini 配置段名
	Dir      string   // 存放科目 Excel 的目录
	Uid      int      // 写入 question.uid，同时作为旧题识别条件之一
	Source   string   // 写入 question.from，同时作为旧题识别条件之一
	Batch    int      // 分批写入条数
	DryRun   bool     // 只解析校验并报告，不删除旧题、不写入
	Workers  int      // 并行解析的文件数，默认 min(NumCPU, 8)
	Subjects []string // 只导入这些科目（按 .xlsx 文件名），为空表示目录下全部导入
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
	opt.Workers = normalizeWorkers(opt.Workers)
	if opt.Source == "" {
		return errors.New("来源(from)不能为空：它和 uid 一起决定哪些旧题会被覆盖")
	}

	// --subject：先把「文件在不在、科目在不在」校验清楚，再决定删旧题的范围。
	// 否则可能什么都没匹配上，却已经按 uid+from 把整批旧题删了。
	subjects := normalizeSubjects(opt.Subjects)
	var (
		subjectSet  map[string]struct{}
		subjectKeys []string
	)
	if len(subjects) > 0 {
		subjectSet = make(map[string]struct{}, len(subjects))
		for _, name := range subjects {
			path := filepath.Join(opt.Dir, name+".xlsx")
			info, err := os.Stat(path)
			if err != nil || info.IsDir() {
				logger.Error("--subject 指定的科目没有对应文件，跳过该科目: %v", path)
				continue
			}

			key, err := GetSubjectKey(path, opt.DBName)
			if err != nil {
				return fmt.Errorf("校验科目 %q 失败: %w", name, err)
			}

			subjectSet[name] = struct{}{}
			subjectKeys = append(subjectKeys, key)
		}

		if len(subjectSet) == 0 {
			return fmt.Errorf("--subject 指定的科目在 %s 下一个都没匹配到，未做任何改动", opt.Dir)
		}

		logger.Info("仅导入指定科目 %d 个: %v", len(subjectSet), subjects)
	}

	starttime := time.Now()
	logger.Info("===startime %v===", starttime.Format("2006-01-02 15:04:05"))
	logger.Info("===db: %v, workdir: %v, uid: %v, from: %v, batch: %v, workers: %v===",
		opt.DBName, opt.Dir, opt.Uid, opt.Source, opt.Batch, opt.Workers)

	dryRun := opt.DryRun
	if dryRun {
		logger.Info("dry-run 模式：只解析并校验，不删除旧题、不写入 question 表")
	}

	// 解析并行、写库串行：
	//   - 每个 .xlsx 的解析互不依赖，用 worker 池并行吃掉 IO/CPU；
	//   - 写库（删旧题 + 分批插入）仍由主协程按到达顺序执行，避免并发写同一张表。
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	type job struct {
		no   int
		path string
	}

	jobs := make(chan job, opt.Workers)
	results := make(chan FileData, opt.Workers)
	walkErr := make(chan error, 1)

	var (
		wg       sync.WaitGroup
		failMu   sync.Mutex
		parseErr []string // 解析失败的文件（单个文件失败不终止整批，末尾汇总）
	)

	skippedByFilter := 0 // 被 --subject 过滤掉的文件数，只在生产者 goroutine 里自增
	dispatched := 0      // 实际派发的文件数，同上

	for i := 0; i < opt.Workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			for j := range jobs {
				qf := NewQuestionFile(j.path, opt.DBName, opt.Uid, opt.Source)
				qf.SetFileNo(j.no)

				info, err := qf.HandleFile()
				if err != nil {
					// 单个文件失败不终止派发：科目不存在、打不开、取不到工作表等
					// 一律记为解析失败，记录后继续处理剩下的文件，末尾汇总。
					logger.Error("解析失败 %v: %v", j.path, err)

					failMu.Lock()
					parseErr = append(parseErr, fmt.Sprintf("%v: %v", filepath.Base(j.path), err))
					failMu.Unlock()

					continue
				}

				select {
				case results <- *info:
				case <-ctx.Done():
					return
				}
			}
		}()
	}

	// 生产者：只负责遍历与派发，不做解析
	go func() {
		defer close(jobs)

		no := 0
		err := filepath.WalkDir(opt.Dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if filepath.Ext(path) != ".xlsx" || d.IsDir() {
				return nil
			}
			if subjectSet != nil {
				name := strings.TrimSuffix(filepath.Base(path), ".xlsx")
				if _, ok := subjectSet[name]; !ok {
					skippedByFilter++
					return nil
				}
			}

			no++
			select {
			case jobs <- job{no: no, path: path}:
				dispatched++
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})

		walkErr <- err
	}()

	// 所有 worker 结束后关闭结果通道，主协程的 range 才会退出
	go func() {
		wg.Wait()
		close(results)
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
		if n, err := CountImported(opt.DBName, opt.Uid, opt.Source, subjectKeys); err != nil {
			logger.Error("dry-run 统计待删除旧题失败（仅提示，不影响解析）: %v", err)
		} else {
			logger.Info("dry-run: 正式导入将删除旧题 %d 条 (uid=%d, from=%s)", n, opt.Uid, opt.Source)
		}
	}

	for result := range results {
		totalRead += len(result.Data)

		// 行级错误不中断，但必须让使用者看见：逐文件提示 + 末尾汇总
		if len(result.Skipped) > 0 {
			totalSkipped += len(result.Skipped)
			logger.Error("跳过 %d 行 %v: %v", len(result.Skipped), result.XFile.Name, result.Skipped)
			for i, rowErr := range result.Skipped {
				if i >= 3 {
					break
				}
				skipSamples = append(skipSamples, fmt.Sprintf("%s %v", filepath.Base(result.XFile.Name), rowErr))
			}
		}

		// 解析全部失败时不删旧数据：确实有数据要写时才删一次
		if !dryRun && !deleted && fatalErr == nil {
			n, err := DeleteImported(opt.DBName, opt.Uid, opt.Source, subjectKeys)
			if err != nil {
				fatalErr = err
				logger.Error("删除旧题失败，本次不再写入: %v", err)
				// 已经不可能写库了，通知还在排队的文件别白解析
				cancel()
			} else {
				deleted = true
				logger.Info("已删除旧题 %d 条 (uid=%d, from=%s)", n, opt.Uid, opt.Source)
			}
		}

		if dryRun {
			totalWritten += len(result.Data)
			logger.Info("%d#, 科目：%s, 文件：%s, 解析：%d, 预计写入：%d", result.XFile.FileNo, result.SubjectKey, result.XFile.Name, len(result.Data), len(result.Data))
			continue
		}

		if fatalErr != nil {
			continue
		}

		written, err := BatchInsertData(result.Data, opt.Batch, opt.DBName)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%v: %v", result.XFile.Name, err))
			logger.Error("写入失败 %v: %v", result.XFile.Name, err)
			continue
		}
		totalWritten += int(written)

		logger.Info("%d#, 科目：%s, 文件：%s, 解析：%d, 写入：%d", result.XFile.FileNo, result.SubjectKey, result.XFile.Name, len(result.Data), written)
	}

	endtime := time.Now()
	logger.Info("===endime %v===", endtime.Format("2006-01-02 15:04:05"))
	logger.Info("===total cost: %v seconds===", endtime.Sub(starttime).Seconds())
	if dryRun {
		logger.Info("dry-run 合计 解析：%d, 预计写入：%d, 跳过行：%d, 解析失败文件：%d, 写入失败文件：%d",
			totalRead, totalWritten, totalSkipped, len(parseErr), len(failures))
	} else {
		logger.Info("===合计 解析：%d, 写入：%d, 跳过行：%d, 解析失败文件：%d, 写入失败文件：%d===",
			totalRead, totalWritten, totalSkipped, len(parseErr), len(failures))
	}
	for _, s := range skipSamples {
		logger.Info("===跳过示例: %v", s)
	}
	for _, s := range parseErr {
		logger.Info("===解析失败示例: %v", s)
	}

	if err := <-walkErr; err != nil && !errors.Is(err, context.Canceled) {
		return fmt.Errorf("遍历目录失败: %w", err)
	}

	if subjectSet != nil {
		logger.Info("--subject 过滤：实际处理 %d 个文件，跳过其它科目文件 %d 个", dispatched, skippedByFilter)
	}

	if fatalErr != nil {
		return fatalErr
	}

	if len(failures) > 0 {
		return fmt.Errorf("%d 个文件写入失败，首个错误: %s", len(failures), failures[0])
	}

	if len(parseErr) > 0 {
		return fmt.Errorf("%d 个文件解析失败，首个错误: %s", len(parseErr), parseErr[0])
	}

	return nil
}

func defaultWorkers() int {
	n := runtime.NumCPU()
	if n > 8 {
		n = 8
	}
	if n < 1 {
		n = 1
	}

	return n
}

// normalizeSubjects 去掉空白与重复项，「A, B」「A」「B」两种写法等价。
func normalizeSubjects(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))

	for _, raw := range in {
		for _, one := range strings.Split(raw, ",") {
			name := strings.TrimSpace(one)
			if name == "" {
				continue
			}
			if _, ok := seen[name]; ok {
				continue
			}
			seen[name] = struct{}{}
			out = append(out, name)
		}
	}

	return out
}

// normalizeWorkers 把 --workers 规整到有效区间：
// 0 或负数表示自动（min(NumCPU, 8)），超过 maxWorkers 的上限一律压到 16。
func normalizeWorkers(n int) int {
	if n <= 0 {
		n = defaultWorkers()
	}
	if n > maxWorkers {
		n = maxWorkers
	}

	return n
}
