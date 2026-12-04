// Package serverlog writes structured process logs to daily files.
package serverlog

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"
)

var logLocation = time.FixedZone("UTC+08:00", 8*60*60)

// Open creates the daily log streams and returns their shared close function.
func Open(directory string, retentionDays int) (*slog.Logger, func() error, error) {
	return open(directory, retentionDays, time.Now)
}

func open(directory string, retentionDays int, now func() time.Time) (*slog.Logger, func() error, error) {
	if err := os.MkdirAll(directory, 0750); err != nil {
		return nil, nil, fmt.Errorf("create log directory: %w", err)
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return nil, nil, fmt.Errorf("open log directory: %w", err)
	}
	diagnostics := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	files := &dailyFiles{root: root, retentionDays: retentionDays, now: now, diagnostics: diagnostics}
	if err := files.rotate(now().In(logLocation).Format(time.DateOnly)); err != nil {
		root.Close()
		return nil, nil, fmt.Errorf("open daily logs: %w", err)
	}
	logger := slog.New(levelHandler{
		standard: slog.NewJSONHandler(stream{files, os.Stdout, false}, nil),
		failure:  slog.NewJSONHandler(stream{files, os.Stderr, true}, nil),
	})
	return logger, files.close, nil
}

type levelHandler struct {
	standard, failure slog.Handler
}

func (h levelHandler) handler(level slog.Level) slog.Handler {
	if level >= slog.LevelError {
		return h.failure
	}
	return h.standard
}

func (h levelHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.handler(level).Enabled(ctx, level)
}

func (h levelHandler) Handle(ctx context.Context, record slog.Record) error {
	record.Time = record.Time.In(logLocation)
	return h.handler(record.Level).Handle(ctx, record)
}

func (h levelHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return levelHandler{h.standard.WithAttrs(attrs), h.failure.WithAttrs(attrs)}
}

func (h levelHandler) WithGroup(name string) slog.Handler {
	return levelHandler{h.standard.WithGroup(name), h.failure.WithGroup(name)}
}

type stream struct {
	files   *dailyFiles
	console io.Writer
	failure bool
}

func (s stream) Write(data []byte) (int, error) {
	_, consoleErr := s.console.Write(data)
	n, fileErr := s.files.write(data, s.failure)
	return n, errors.Join(consoleErr, fileErr)
}

type dailyFiles struct {
	mu                  sync.Mutex
	root                *os.Root
	retentionDays       int
	now                 func() time.Time
	diagnostics         *slog.Logger
	day                 string
	standard, failure   *os.File
	lastWriteDiagnostic time.Time
}

func (f *dailyFiles) write(data []byte, failure bool) (n int, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	now := f.now().In(logLocation)
	defer func() {
		if err != nil && (f.lastWriteDiagnostic.IsZero() || now.Sub(f.lastWriteDiagnostic) >= time.Minute) {
			f.diagnostics.Error("write daily log", "error", err)
			f.lastWriteDiagnostic = now
		}
	}()

	if f.standard == nil {
		return 0, os.ErrClosed
	}
	if day := now.Format(time.DateOnly); day != f.day {
		if err := f.rotate(day); err != nil {
			return 0, err
		}
	}
	if failure {
		return f.failure.Write(data)
	}
	return f.standard.Write(data)
}

func (f *dailyFiles) rotate(day string) error {
	standard, err := f.openFile("server-" + day + ".log")
	if err != nil {
		return err
	}
	failure, err := f.openFile("error-" + day + ".log")
	if err != nil {
		standard.Close()
		return err
	}
	if f.standard != nil {
		if err := errors.Join(f.standard.Close(), f.failure.Close()); err != nil {
			f.diagnostics.Error("close previous daily logs", "error", err)
		}
	}
	f.standard, f.failure, f.day = standard, failure, day
	if err := f.prune(); err != nil {
		f.diagnostics.Error("prune daily logs", "error", err)
	}
	return nil
}

func (f *dailyFiles) openFile(name string) (*os.File, error) {
	info, err := f.root.Lstat(name)
	if err == nil && !info.Mode().IsRegular() {
		return nil, fmt.Errorf("log file %q is not a regular file", name)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return f.root.OpenFile(name, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0640)
}

func (f *dailyFiles) prune() error {
	if f.retentionDays == 0 {
		return nil
	}
	day, err := time.Parse(time.DateOnly, f.day)
	if err != nil {
		return err
	}
	cutoff := day.AddDate(0, 0, 1-f.retentionDays)
	entries, err := fs.ReadDir(f.root.FS(), ".")
	if err != nil {
		return err
	}
	var cleanupErr error
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		name := entry.Name()
		stamp, named := strings.CutPrefix(name, "server-")
		if !named {
			stamp, named = strings.CutPrefix(name, "error-")
		}
		stamp, isLog := strings.CutSuffix(stamp, ".log")
		if !named || !isLog {
			continue
		}
		fileDay, err := time.Parse(time.DateOnly, stamp)
		if err != nil || !fileDay.Before(cutoff) {
			continue
		}
		if err := f.root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			cleanupErr = errors.Join(cleanupErr, err)
		}
	}
	return cleanupErr
}

func (f *dailyFiles) close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.standard == nil {
		return nil
	}
	err := errors.Join(f.standard.Close(), f.failure.Close(), f.root.Close())
	f.standard, f.failure = nil, nil
	return err
}
