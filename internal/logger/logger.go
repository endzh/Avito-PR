package logger

import (
	"context"
	"log/slog"
	"os"
	"runtime"
	"strconv"
	"strings"
)

type Logger interface {
	Debug(ctx context.Context, msg string, args ...interface{})
	Info(ctx context.Context, msg string, args ...interface{})
	Warn(ctx context.Context, msg string, args ...interface{})
	Error(ctx context.Context, msg string, args ...interface{})
	With(args ...interface{}) Logger
}

type StructuredLogger struct {
	logger *slog.Logger
}

func New(level string) *StructuredLogger {
	var slogLevel slog.Level
	switch strings.ToLower(level) {
	case "debug":
		slogLevel = slog.LevelDebug
	case "info":
		slogLevel = slog.LevelInfo
	case "warn", "warning":
		slogLevel = slog.LevelWarn
	case "error":
		slogLevel = slog.LevelError
	default:
		slogLevel = slog.LevelInfo
	}

	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slogLevel,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if a.Key == "password" || a.Key == "token" || a.Key == "authorization" {
				return slog.String(a.Key, "***REDACTED***")
			}
			return a
		},
	})

	return &StructuredLogger{
		logger: slog.New(handler),
	}
}

func (l *StructuredLogger) Debug(ctx context.Context, msg string, args ...interface{}) {
	l.log(ctx, slog.LevelDebug, msg, args...)
}

func (l *StructuredLogger) Info(ctx context.Context, msg string, args ...interface{}) {
	l.log(ctx, slog.LevelInfo, msg, args...)
}

func (l *StructuredLogger) Warn(ctx context.Context, msg string, args ...interface{}) {
	l.log(ctx, slog.LevelWarn, msg, args...)
}

func (l *StructuredLogger) Error(ctx context.Context, msg string, args ...interface{}) {
	l.log(ctx, slog.LevelError, msg, args...)
}

func (l *StructuredLogger) log(ctx context.Context, level slog.Level, msg string, args ...interface{}) {
	if !l.logger.Enabled(ctx, level) {
		return
	}

	pc, file, line, ok := runtime.Caller(2)
	var source string
	if ok {
		fn := runtime.FuncForPC(pc)
		if fn != nil {
			source = fn.Name() + ":" + strconv.Itoa(line)
		} else {
			source = file + ":" + strconv.Itoa(line)
		}
	}

	allArgs := make([]interface{}, 0, len(args)+2)
	allArgs = append(allArgs, "source", source)

	if ctx != nil {
		if requestID, ok := ctx.Value("request_id").(string); ok && requestID != "" {
			allArgs = append(allArgs, "request_id", requestID)
		}
		if userID, ok := ctx.Value("user_id").(string); ok && userID != "" {
			allArgs = append(allArgs, "user_id", userID)
		}
	}

	allArgs = append(allArgs, args...)

	switch level {
	case slog.LevelDebug:
		l.logger.DebugContext(ctx, msg, allArgs...)
	case slog.LevelInfo:
		l.logger.InfoContext(ctx, msg, allArgs...)
	case slog.LevelWarn:
		l.logger.WarnContext(ctx, msg, allArgs...)
	case slog.LevelError:
		l.logger.ErrorContext(ctx, msg, allArgs...)
	}
}

func (l *StructuredLogger) With(args ...interface{}) Logger {
	return &StructuredLogger{
		logger: l.logger.With(args...),
	}
}

type NopLogger struct{}

func (n *NopLogger) Debug(ctx context.Context, msg string, args ...interface{}) {}
func (n *NopLogger) Info(ctx context.Context, msg string, args ...interface{})  {}
func (n *NopLogger) Warn(ctx context.Context, msg string, args ...interface{})  {}
func (n *NopLogger) Error(ctx context.Context, msg string, args ...interface{}) {}
func (n *NopLogger) With(args ...interface{}) Logger                            { return n }

func NewNopLogger() Logger {
	return &NopLogger{}
}
