/*
 * @Author: qizk qizk@mail.open.com.cn
 * @Date: 2024-08-29 16:22:14
 * @LastEditors: qizk qizk@lenovo.home.cn
 * @LastEditTime: 2026-12-04 10:20:00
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

const (
	// maxWorkers 解析并发上限：再多也没有收益，还会挤占数据库连接池
	maxWorkers = 16
	// maxSkipSamples 汇总时最多列出的跳过示例条数
	maxSkipSamples = 3

	defaultDir   = "./runtime/xlsx"
	defaultBatch = 100
)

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

// Run 导入入口，流程只做编排：
// 规整参数 → 解析 --subject 范围 → 打印开场 → dry-run 预览 → 解析并行 / 写库串行 → 汇总退出。
func (c CMD_ZDS_QSP) Run() error {
	opt, err := c.prepare()
	if err != nil {
		return err
	}

	scope, err := resolveScope(opt)
	if err != nil {
		return err
	}

	r := &importRun{opt: opt, scope: scope, start: time.Now()}
	r.logHead()
	r.previewPendingDelete()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r.cancel = cancel

	results, walkErr := r.startPipeline(ctx)
	r.writeResults(results)

	return r.finish(walkErr)
}

// prepare 补齐默认值并校验必填项
func (c CMD_ZDS_QSP) prepare() (Options, error) {
	opt := c.Options
	if opt.Dir == "" {
		opt.Dir = defaultDir
	}
	if opt.Batch <= 0 {
		opt.Batch = defaultBatch
	}
	opt.Workers = normalizeWorkers(opt.Workers)

	if opt.Source == "" {
		return Options{}, errors.New("来源(from)不能为空：它和 uid 一起决定哪些旧题会被覆盖")
	}

	return opt, nil
}

// runScope 本次导入的范围：names 过滤要解析的文件，keys 限定删/统计旧题的科目。
type runScope struct {
	names map[string]struct{} // nil 表示目录下全部文件
	keys  []string            // 为空表示按 uid + from 整批处理
}

// match 判断某个 .xlsx 是否在本次导入范围内
func (s runScope) match(path string) bool {
	if s.names == nil {
		return true
	}

	name := strings.TrimSuffix(filepath.Base(path), ".xlsx")
	_, ok := s.names[name]

	return ok
}

// resolveScope 解析 --subject：先确认「文件在不在、科目在不在」，再决定删旧题的范围。
// 否则可能什么都没匹配上，却已经按 uid+from 把整批旧题删了。
func resolveScope(opt Options) (runScope, error) {
	subjects := normalizeSubjects(opt.Subjects)
	if len(subjects) == 0 {
		return runScope{}, nil
	}

	scope := runScope{names: make(map[string]struct{}, len(subjects))}
	for _, name := range subjects {
		path := filepath.Join(opt.Dir, name+".xlsx")

		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			logger.Error("--subject 指定的科目没有对应文件，跳过该科目: %v", path)
			continue
		}

		key, err := GetSubjectKey(path, opt.DBName)
		if err != nil {
			return runScope{}, fmt.Errorf("校验科目 %q 失败: %w", name, err)
		}

		scope.names[name] = struct{}{}
		scope.keys = append(scope.keys, key)
	}

	if len(scope.names) == 0 {
		return runScope{}, fmt.Errorf("--subject 指定的科目在 %s 下一个都没匹配到，未做任何改动", opt.Dir)
	}

	logger.Info("仅导入指定科目 %d 个: %v", len(scope.names), subjects)

	return scope, nil
}

// importRun 一次导入的运行时状态与统计数据
type importRun struct {
	opt    Options
	scope  runScope
	start  time.Time
	cancel context.CancelFunc

	mu       sync.Mutex
	parseErr []string // 解析失败的文件，worker 并发追加

	// 只有生产者 goroutine 写，主协程在结果通道关闭后读
	dispatched int
	skipped    int

	// 以下只在主协程读改
	deleted      bool
	totalRead    int
	totalWritten int
	totalSkipped int
	skipSamples  []string
	failures     []string
	fatalErr     error
}

// startPipeline 启动「生产者 + worker 池」，返回解析结果与遍历错误。
// 解析并行、写库串行：写库仍由主协程按到达顺序执行，避免并发写同一张表。
func (r *importRun) startPipeline(ctx context.Context) (<-chan FileData, <-chan error) {
	jobs := make(chan parseJob, r.opt.Workers)
	results := make(chan FileData, r.opt.Workers)
	walkErr := make(chan error, 1)

	var wg sync.WaitGroup
	for i := 0; i < r.opt.Workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.parseWorker(ctx, jobs, results)
		}()
	}

	go r.dispatch(ctx, jobs, walkErr)

	// 所有 worker 结束后关闭结果通道，主协程的 range 才会退出
	go func() {
		wg.Wait()
		close(results)
	}()

	return results, walkErr
}

// dispatch 生产者：只负责遍历、按科目过滤与派发，不做解析
func (r *importRun) dispatch(ctx context.Context, jobs chan<- parseJob, walkErr chan<- error) {
	defer close(jobs)

	no := 0
	err := filepath.WalkDir(r.opt.Dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || filepath.Ext(path) != ".xlsx" {
			return nil
		}
		if !r.scope.match(path) {
			r.skipped++
			return nil
		}

		no++
		select {
		case jobs <- parseJob{no: no, path: path}:
			r.dispatched++
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})

	walkErr <- err
}

// parseWorker 解析派发到的文件；失败只记录、不终止整批，坏文件不影响其余文件
func (r *importRun) parseWorker(ctx context.Context, jobs <-chan parseJob, results chan<- FileData) {
	for j := range jobs {
		qf := NewQuestionFile(j.path, r.opt.DBName, r.opt.Uid, r.opt.Source)
		qf.SetFileNo(j.no)

		info, err := qf.HandleFile()
		if err != nil {
			// 科目不存在、打不开、取不到工作表等一律记为解析失败，末尾汇总
			logger.Error("解析失败 %v: %v", j.path, err)
			r.addParseErr(fmt.Sprintf("%v: %v", filepath.Base(j.path), err))
			continue
		}

		select {
		case results <- *info:
		case <-ctx.Done():
			return
		}
	}
}

func (r *importRun) addParseErr(msg string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.parseErr = append(r.parseErr, msg)
}

// writeResults 主协程消费解析结果并串行写库
func (r *importRun) writeResults(results <-chan FileData) {
	for result := range results {
		r.writeOne(result)
	}
}

// writeOne 处理单个文件的解析结果：统计行级跳过 → 首次删旧题 → 分批写入
func (r *importRun) writeOne(fd FileData) {
	r.collectSkipped(fd)

	if r.opt.DryRun {
		r.totalWritten += len(fd.Data)
		logger.Info("%d#, 科目：%s, 文件：%s, 解析：%d, 预计写入：%d",
			fd.XFile.FileNo, fd.SubjectKey, fd.XFile.Name, len(fd.Data), len(fd.Data))
		return
	}

	if !r.ensureOldDeleted() {
		return
	}

	written, err := BatchInsertData(fd.Data, r.opt.Batch, r.opt.DBName)
	if err != nil {
		r.failures = append(r.failures, fmt.Sprintf("%v: %v", fd.XFile.Name, err))
		logger.Error("写入失败 %v: %v", fd.XFile.Name, err)
		return
	}
	r.totalWritten += int(written)

	logger.Info("%d#, 科目：%s, 文件：%s, 解析：%d, 写入：%d",
		fd.XFile.FileNo, fd.SubjectKey, fd.XFile.Name, len(fd.Data), written)
}

// collectSkipped 累计解析条数与行级跳过；行级错误不中断，但必须让使用者看见
func (r *importRun) collectSkipped(fd FileData) {
	r.totalRead += len(fd.Data)

	if len(fd.Skipped) == 0 {
		return
	}

	r.totalSkipped += len(fd.Skipped)
	logger.Error("跳过 %d 行 %v: %v", len(fd.Skipped), fd.XFile.Name, fd.Skipped)

	for i, rowErr := range fd.Skipped {
		if i >= maxSkipSamples {
			break
		}
		r.skipSamples = append(r.skipSamples, fmt.Sprintf("%s %v", filepath.Base(fd.XFile.Name), rowErr))
	}
}

// ensureOldDeleted 在确实有数据要写时删一次同批旧题，返回本次是否还能继续写库。
// 解析全部失败时不会走到这里，避免先把旧数据清了却什么也没写进去。
func (r *importRun) ensureOldDeleted() bool {
	if r.deleted {
		return r.fatalErr == nil
	}
	if r.fatalErr != nil {
		return false
	}

	n, err := DeleteImported(r.opt.DBName, r.opt.Uid, r.opt.Source, r.scope.keys)

	r.deleted = true
	if err != nil {
		r.fatalErr = err
		logger.Error("删除旧题失败，本次不再写入: %v", err)
		// 已经不可能写库了，通知还在排队的文件别白解析
		r.cancel()
		return false
	}

	logger.Info("已删除旧题 %d 条 (uid=%d, from=%s)", n, r.opt.Uid, r.opt.Source)

	return true
}

func (r *importRun) logHead() {
	logger.Info("===startime %v===", r.start.Format("2006-01-02 15:04:05"))
	logger.Info("===db: %v, workdir: %v, uid: %v, from: %v, batch: %v, workers: %v===",
		r.opt.DBName, r.opt.Dir, r.opt.Uid, r.opt.Source, r.opt.Batch, r.opt.Workers)

	if r.opt.DryRun {
		logger.Info("dry-run 模式：只解析并校验，不删除旧题、不写入 question 表")
	}
}

// previewPendingDelete dry-run 下先报告「正式导入会删掉多少条旧题」
func (r *importRun) previewPendingDelete() {
	if !r.opt.DryRun {
		return
	}

	n, err := CountImported(r.opt.DBName, r.opt.Uid, r.opt.Source, r.scope.keys)
	if err != nil {
		logger.Error("dry-run 统计待删除旧题失败（仅提示，不影响解析）: %v", err)
		return
	}

	logger.Info("dry-run: 正式导入将删除旧题 %d 条 (uid=%d, from=%s)", n, r.opt.Uid, r.opt.Source)
}

// finish 打印耗时与汇总，并按「致命错误 > 写入失败 > 解析失败」的顺序给出退出原因
func (r *importRun) finish(walkErr <-chan error) error {
	endtime := time.Now()
	logger.Info("===endime %v===", endtime.Format("2006-01-02 15:04:05"))
	logger.Info("===total cost: %v seconds===", endtime.Sub(r.start).Seconds())

	r.logTotals()
	for _, s := range r.skipSamples {
		logger.Info("===跳过示例: %v", s)
	}

	r.mu.Lock()
	parseErr := append([]string(nil), r.parseErr...)
	r.mu.Unlock()
	for _, s := range parseErr {
		logger.Info("===解析失败示例: %v", s)
	}

	if err := <-walkErr; err != nil && !errors.Is(err, context.Canceled) {
		return fmt.Errorf("遍历目录失败: %w", err)
	}

	if r.scope.names != nil {
		logger.Info("--subject 过滤：实际处理 %d 个文件，跳过其它科目文件 %d 个", r.dispatched, r.skipped)
	}

	return r.result(parseErr)
}

func (r *importRun) logTotals() {
	if r.opt.DryRun {
		logger.Info("dry-run 合计 解析：%d, 预计写入：%d, 跳过行：%d, 解析失败文件：%d, 写入失败文件：%d",
			r.totalRead, r.totalWritten, r.totalSkipped, len(r.parseErr), len(r.failures))
		return
	}

	logger.Info("===合计 解析：%d, 写入：%d, 跳过行：%d, 解析失败文件：%d, 写入失败文件：%d===",
		r.totalRead, r.totalWritten, r.totalSkipped, len(r.parseErr), len(r.failures))
}

// result 决定本次导入是否算失败：致命错误优先，其次写入失败，最后解析失败
func (r *importRun) result(parseErr []string) error {
	switch {
	case r.fatalErr != nil:
		return r.fatalErr
	case len(r.failures) > 0:
		return fmt.Errorf("%d 个文件写入失败，首个错误: %s", len(r.failures), r.failures[0])
	case len(parseErr) > 0:
		return fmt.Errorf("%d 个文件解析失败，首个错误: %s", len(parseErr), parseErr[0])
	}

	return nil
}

// parseJob 一个待解析的 .xlsx
type parseJob struct {
	no   int // 遍历序号，用于日志里区分文件
	path string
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
