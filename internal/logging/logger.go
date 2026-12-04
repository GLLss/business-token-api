package logging

import (
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"time"
)

type Logger struct {
	mu     sync.Mutex
	out    io.Writer
	level  string
	fields map[string]any
}

func New(out io.Writer, level string) *Logger {
	return &Logger{out: out, level: level, fields: map[string]any{}}
}

func (l *Logger) Info(message string, fields map[string]any) {
	l.log("info", message, fields)
}

func (l *Logger) Warn(message string, fields map[string]any) {
	l.log("warn", message, fields)
}

func (l *Logger) Error(message string, fields map[string]any) {
	l.log("error", message, fields)
}

func (l *Logger) log(level, message string, fields map[string]any) {
	if !shouldLog(l.level, level) {
		return
	}
	entry := map[string]any{
		"level":     level,
		"message":   message,
		"timestamp": time.Now().UTC().Format(time.RFC3339Nano),
	}
	for key, value := range l.fields {
		entry[key] = value
	}
	for key, value := range fields {
		entry[key] = value
	}
	data, err := json.Marshal(entry)
	if err != nil {
		data = []byte(fmt.Sprintf(`{"level":"error","message":"log marshal failed","error":%q}`, err.Error()))
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, _ = l.out.Write(append(data, '\n'))
}

func shouldLog(configured, current string) bool {
	levels := map[string]int{"debug": 10, "info": 20, "warn": 30, "error": 40}
	return levels[current] >= levels[configured]
}
