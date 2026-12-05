package logging

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
)

const (
	maxLogSize  = 2 * 1024 * 1024
	logFileName = "monogit.log"
)

var (
	Logger *slog.Logger
	mu     sync.RWMutex
	writer io.WriteCloser
)

func setLogger(l *slog.Logger, w io.WriteCloser) {
	mu.Lock()
	defer mu.Unlock()
	if writer != nil && writer != w {
		_ = writer.Close()
	}
	writer = w
	Logger = l
}

func getLogger() *slog.Logger {
	mu.RLock()
	defer mu.RUnlock()
	return Logger
}

func Init() {
	configDir, err := os.UserConfigDir()
	if err != nil {
		homeDir, homeErr := os.UserHomeDir()
		if homeErr != nil || homeDir == "" {
			setLogger(slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
			return
		}
		configDir = filepath.Join(homeDir, ".config")
	}
	logDir := filepath.Join(configDir, "monogit")

	if err := os.MkdirAll(logDir, 0700); err != nil {
		setLogger(slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
		return
	}

	logPath := filepath.Join(logDir, logFileName)

	fi, statErr := os.Lstat(logPath)
	if statErr == nil && fi.Mode()&os.ModeSymlink != 0 {
		setLogger(slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
		return
	}
	if statErr == nil && fi.Size() > maxLogSize {
		oldPath := logPath + ".old"
		_ = os.Rename(logPath, oldPath)
	}

	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		setLogger(slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
		return
	}

	level := slog.LevelInfo
	if os.Getenv("MONOGIT_DEBUG") != "" {
		level = slog.LevelDebug
	}

	setLogger(slog.New(slog.NewTextHandler(f, &slog.HandlerOptions{
		Level: level,
	})), f)
}

func Close() {
	mu.Lock()
	defer mu.Unlock()
	Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	if writer != nil {
		_ = writer.Close()
		writer = nil
	}
}

func Debug(msg string, args ...any) {
	if l := getLogger(); l != nil {
		l.Debug(msg, args...)
	}
}

func Info(msg string, args ...any) {
	if l := getLogger(); l != nil {
		l.Info(msg, args...)
	}
}

func Error(msg string, args ...any) {
	if l := getLogger(); l != nil {
		l.Error(msg, args...)
	}
}

func Warn(msg string, args ...any) {
	if l := getLogger(); l != nil {
		l.Warn(msg, args...)
	}
}
