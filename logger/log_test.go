package logger

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// captureStdout 把 os.Stdout 换成管道，返回读取端与还原函数。
// 必须在 Init 之前调用：Init 会用当时的 os.Stdout 组装 MultiWriter。
func captureStdout(t *testing.T) (*os.File, func()) {
	t.Helper()

	orig := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("创建管道失败: %v", err)
	}
	os.Stdout = w

	return r, func() {
		_ = w.Close()
		os.Stdout = orig
	}
}

// loadDir 返回：
//   - 日志文件内容（按天命名，测试里直接读目录下唯一的 *_app.log）
//   - 屏幕内容
func readAll(t *testing.T, dir string, stdout *os.File) (string, string) {
	t.Helper()

	matches, err := filepath.Glob(filepath.Join(dir, "*_app.log"))
	if err != nil {
		t.Fatalf("查找日志文件失败: %v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("期望 1 个日志文件，实际 %d 个: %v", len(matches), matches)
	}

	content, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatalf("读取日志文件失败: %v", err)
	}

	buf := make([]byte, 64*1024)
	n, _ := stdout.Read(buf)

	return string(content), string(buf[:n])
}

// TestInitCreatesMissingDirAndWritesBothPlaces 目录不存在要自动创建，且同一行同时进文件和屏幕
func TestInitCreatesMissingDirAndWritesBothPlaces(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "not", "exist", "logs")

	out, restore := captureStdout(t)
	defer restore()

	if err := Init(dir); err != nil {
		t.Fatalf("Init 应自动创建目录，实际报错: %v", err)
	}
	t.Cleanup(func() { _ = Close() })

	Info("导入开始 uid=%d", 36)
	Error("第 %d 行有问题", 7)

	// 先关掉写端，读端才能读到 EOF 之前的全部内容
	_ = Close()

	fileContent, screen := readAll(t, dir, out)

	for _, want := range []string{"[Info] 导入开始 uid=36", "[Error] 第 7 行有问题"} {
		if !strings.Contains(fileContent, want) {
			t.Fatalf("日志文件缺少 %q，实际内容:\n%s", want, fileContent)
		}
		if !strings.Contains(screen, want) {
			t.Fatalf("屏幕输出缺少 %q，实际内容:\n%s", want, screen)
		}
	}
}

// TestInitTwiceClosesOldHandle 重复 Init 必须切到新目录，旧文件不再被写入
func TestInitTwiceClosesOldHandle(t *testing.T) {
	first := filepath.Join(t.TempDir(), "first")
	second := filepath.Join(t.TempDir(), "second")

	if err := Init(first); err != nil {
		t.Fatalf("第一次 Init 失败: %v", err)
	}
	Info("should stay in first file")

	if err := Init(second); err != nil {
		t.Fatalf("第二次 Init 失败: %v", err)
	}
	t.Cleanup(func() { _ = Close() })

	Info("should go to second file")
	_ = Close()

	read := func(dir string) string {
		matches, _ := filepath.Glob(filepath.Join(dir, "*_app.log"))
		if len(matches) != 1 {
			t.Fatalf("%s 下日志文件数异常: %v", dir, matches)
		}
		b, err := os.ReadFile(matches[0])
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", dir, err)
		}
		return string(b)
	}

	firstContent := read(first)
	secondContent := read(second)

	if !strings.Contains(firstContent, "should stay in first file") {
		t.Fatalf("第一个文件丢了首条日志:\n%s", firstContent)
	}
	if strings.Contains(firstContent, "should go to second file") {
		t.Fatalf("切换后仍在写旧文件:\n%s", firstContent)
	}
	if !strings.Contains(secondContent, "should go to second file") {
		t.Fatalf("新文件没有收到切换后的日志:\n%s", secondContent)
	}
}

// TestConcurrentWritesKeepLinesIntact 并发写日志不能出现半行/串行错乱
func TestConcurrentWritesKeepLinesIntact(t *testing.T) {
	dir := t.TempDir()
	if err := Init(dir); err != nil {
		t.Fatalf("Init 失败: %v", err)
	}
	t.Cleanup(func() { _ = Close() })

	const goroutines, perG = 20, 25

	var wg sync.WaitGroup
	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < perG; i++ {
				Info("msg-%d-%d", g, i)
			}
		}(g)
	}
	wg.Wait()
	_ = Close()

	matches, _ := filepath.Glob(filepath.Join(dir, "*_app.log"))
	if len(matches) != 1 {
		t.Fatalf("日志文件数异常: %v", matches)
	}
	content, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatalf("读取日志失败: %v", err)
	}

	lineRe := regexp.MustCompile(`^\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2} \[Info\] msg-\d+-\d+$`)
	lines := strings.Split(strings.TrimRight(string(content), "\n"), "\n")
	if len(lines) != goroutines*perG {
		t.Fatalf("期望 %d 行，实际 %d 行", goroutines*perG, len(lines))
	}
	for i, line := range lines {
		if !lineRe.MatchString(line) {
			t.Fatalf("第 %d 行被写坏: %q", i+1, line)
		}
	}
}

// TestCloseIsIdempotent 关闭后继续写只走屏幕，不 panic；重复 Close 不报错
func TestCloseIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	if err := Init(dir); err != nil {
		t.Fatalf("Init 失败: %v", err)
	}

	if err := Close(); err != nil {
		t.Fatalf("首次 Close 报错: %v", err)
	}
	if err := Close(); err != nil {
		t.Fatalf("重复 Close 应幂等，实际报错: %v", err)
	}

	Info("关闭后仍能输出") // 只写屏幕，不应 panic
}

// TestInitReportsBadDir 目录无法创建时必须返回错误，而不是静默丢掉日志
func TestInitReportsBadDir(t *testing.T) {
	// 用一个已存在的普通文件当目录，MkdirAll 必然失败
	f := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatalf("准备文件失败: %v", err)
	}

	if err := Init(filepath.Join(f, "logs")); err == nil {
		t.Fatal("目录不可创建时应返回错误")
	}
	if err := Close(); err != nil {
		t.Fatalf("Close 报错: %v", err)
	}
}
