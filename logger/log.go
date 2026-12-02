/*
 * @Description: 统一日志入口。
 *
 * 设计要点（对应 todo 第 7 项）：
 *  1. 只有一条输出路径：每行同时写屏幕与当天日志文件（io.MultiWriter），不再靠 SetOutput 全局切换；
 *  2. 首次写日志或调用 Init 时 MkdirAll 建目录并打开文件，失败会明确报告，不再被 `_` 丢弃；
 *  3. 全局互斥锁保护「初始化 + 写入」，多 goroutine 并发写不会串行错乱；
 *  4. 提供 Close()，可重复调用；重复 Init（换目录/跨天）会关闭旧句柄，不泄漏 fd。
 */
package logger

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// DefaultDir 默认日志目录（与 my.ini 的 [paths] runtime 保持一致）
const DefaultDir = "runtime"

var (
	mu      sync.Mutex
	writer  io.Writer = os.Stdout
	file    *os.File
	ready   bool
	initErr error
)

// Init 指定日志目录并打开当天日志文件。可重复调用：旧句柄会被关闭。
func Init(dir string) error {
	if dir == "" {
		dir = DefaultDir
	}

	mu.Lock()
	defer mu.Unlock()

	return initLocked(dir)
}

// initLocked 调用方需持有 mu
func initLocked(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建日志目录 %s 失败: %w", dir, err)
	}

	name := filepath.Join(dir, time.Now().Format("2006_01_02")+"_app.log")
	f, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("打开日志文件 %s 失败: %w", name, err)
	}

	if file != nil {
		_ = file.Close()
	}
	file = f
	writer = io.MultiWriter(os.Stdout, f)
	ready = true
	initErr = nil

	return nil
}

// Close 关闭日志文件，之后只输出到屏幕。幂等。
func Close() error {
	mu.Lock()
	defer mu.Unlock()

	if file == nil {
		return nil
	}

	err := file.Close()
	file = nil
	writer = os.Stdout
	ready = false

	return err
}

// Info 输出普通日志
func Info(msg string, v ...any) {
	write("Info", msg, v...)
}

// Error 输出错误日志
func Error(msg string, v ...any) {
	write("Error", msg, v...)
}

func write(level, msg string, v ...any) {
	line := time.Now().Format("2006/01/02 15:04:05") + " [" + level + "] " + fmt.Sprintf(msg, v...) + "\n"

	mu.Lock()
	defer mu.Unlock()

	// 延迟初始化：调用方没显式 Init 时，第一次写日志就把文件备好
	if !ready && initErr == nil {
		if err := initLocked(DefaultDir); err != nil {
			initErr = err
			fmt.Fprintf(os.Stderr, "[logger] 日志文件初始化失败，本次运行只输出到屏幕: %v\n", err)
		}
	}

	_, _ = io.WriteString(writer, line)
}
