package agent

import (
	"fmt"
	"time"
)

type LogLevel int

const (
	LevelDebug LogLevel = iota
	LevelInfo
	LevelWarn
	LevelError
)

func (l LogLevel) String() string {
	switch l {
	case LevelDebug:
		return "DEBUG"
	case LevelInfo:
		return "INFO"
	case LevelWarn:
		return "WARN"
	case LevelError:
		return "ERROR"
	default:
		return "UNKNOWN"
	}
}

type Logger interface {
	Log(level LogLevel, msg string, attrs map[string]any)
}

type defaultLogger struct{}

func (l *defaultLogger) Log(level LogLevel, msg string, attrs map[string]any) {
	if level < LevelInfo {
		return
	}

	attrStr := ""
	if len(attrs) > 0 {
		attrStr = fmt.Sprintf(" | attrs: %+v", attrs)
	}

	fmt.Printf("[%s] %s [%s] %s%s\n",
		time.Now().Format("15:04:05"),
		level.String(),
		"Agent",
		msg,
		attrStr,
	)
}
