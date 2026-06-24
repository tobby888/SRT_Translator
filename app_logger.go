package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const maxLogSize = 5 << 20

type AppLogger struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	file     *os.File
	initErr  error
}

func NewAppLogger() *AppLogger {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return &AppLogger{initErr: fmt.Errorf("获取用户配置目录失败: %w", err)}
	}
	return newAppLogger(filepath.Join(configDir, "SRTTranslator", "logs", "app.log"), maxLogSize)
}

func newAppLogger(path string, maxBytes int64) *AppLogger {
	logger := &AppLogger{path: path, maxBytes: maxBytes}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		logger.initErr = fmt.Errorf("创建日志目录失败: %w", err)
		return logger
	}
	if err := logger.openFile(); err != nil {
		logger.initErr = err
		return logger
	}
	logger.Infof("application_started log_path=%q", path)
	return logger
}

func (l *AppLogger) Path() (string, error) {
	if l == nil {
		return "", fmt.Errorf("日志系统未初始化")
	}
	if l.initErr != nil {
		return "", l.initErr
	}
	return l.path, nil
}

func (l *AppLogger) Infof(format string, args ...any) {
	l.write("INFO", fmt.Sprintf(format, args...))
}

func (l *AppLogger) Errorf(format string, args ...any) {
	l.write("ERROR", fmt.Sprintf(format, args...))
}

func (l *AppLogger) ModelParseFailure(batchStart, batchEnd, attempt int, parseErr error, response string) {
	if l == nil || l.initErr != nil {
		return
	}

	header := fmt.Sprintf(
		"batch=%d-%d attempt=%d parse_error=%q response_chars=%d",
		batchStart, batchEnd, attempt, parseErr.Error(), len([]rune(response)),
	)
	block := fmt.Sprintf(
		"%s\n----- MODEL RESPONSE BEGIN batch=%d-%d attempt=%d -----\n%s\n----- MODEL RESPONSE END batch=%d-%d attempt=%d -----",
		header, batchStart, batchEnd, attempt, response, batchStart, batchEnd, attempt,
	)
	l.write("ERROR", block)
}

func (l *AppLogger) write(level, message string) {
	if l == nil || l.initErr != nil {
		return
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	entry := fmt.Sprintf("%s %-5s %s\n", time.Now().Format(time.RFC3339Nano), level, strings.TrimRight(message, "\n"))
	if err := l.rotateIfNeeded(int64(len(entry))); err != nil {
		return
	}
	_, _ = l.file.WriteString(entry)
	_ = l.file.Sync()
}

func (l *AppLogger) rotateIfNeeded(incoming int64) error {
	info, err := l.file.Stat()
	if err != nil {
		return err
	}
	if info.Size()+incoming <= l.maxBytes {
		return nil
	}

	if err := l.file.Close(); err != nil {
		return err
	}
	backup := l.path + ".1"
	_ = os.Remove(backup)
	if err := os.Rename(l.path, backup); err != nil && !os.IsNotExist(err) {
		return err
	}
	return l.openFile()
}

func (l *AppLogger) openFile() error {
	file, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("打开日志文件失败: %w", err)
	}
	l.file = file
	return nil
}
