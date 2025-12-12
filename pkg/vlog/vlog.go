// Package vlog provides logging facilities for OVS operations.
package vlog

import (
	"fmt"
	"io"
	"log"
	"os"
	"sync"
	"time"
)

// Level represents the logging level.
type Level int

const (
	// LevelDebug is the debug log level.
	LevelDebug Level = iota
	// LevelInfo is the info log level.
	LevelInfo
	// LevelWarn is the warning log level.
	LevelWarn
	// LevelError is the error log level.
	LevelError
	// LevelFatal is the fatal log level.
	LevelFatal
	// LevelOff disables logging.
	LevelOff
)

// String returns the string representation of the log level.
func (l Level) String() string {
	switch l {
	case LevelDebug:
		return "DBG"
	case LevelInfo:
		return "INFO"
	case LevelWarn:
		return "WARN"
	case LevelError:
		return "ERR"
	case LevelFatal:
		return "EMER"
	default:
		return "OFF"
	}
}

// ParseLevel parses a string to a Level.
func ParseLevel(s string) Level {
	switch s {
	case "dbg", "debug", "DBG", "DEBUG":
		return LevelDebug
	case "info", "INFO":
		return LevelInfo
	case "warn", "warning", "WARN", "WARNING":
		return LevelWarn
	case "err", "error", "ERR", "ERROR":
		return LevelError
	case "emer", "fatal", "EMER", "FATAL":
		return LevelFatal
	default:
		return LevelOff
	}
}

// Destination represents a log destination.
type Destination int

const (
	// DestConsole is the console destination.
	DestConsole Destination = iota
	// DestFile is the file destination.
	DestFile
	// DestSyslog is the syslog destination.
	DestSyslog
)

// Logger is the OVS logging structure.
type Logger struct {
	mu          sync.RWMutex
	name        string
	levels      map[Destination]Level
	logger      *log.Logger
	fileLogger  *log.Logger
	file        *os.File
	startTime   time.Time
	msgNum      uint64
	initialized bool
}

var (
	// Default logger instance.
	defaultLogger *Logger
	loggerMu      sync.RWMutex
	loggers       = make(map[string]*Logger)
)

func init() {
	defaultLogger = New("ovs")
	defaultLogger.Init()
}

// New creates a new logger with the given module name.
func New(name string) *Logger {
	loggerMu.Lock()
	defer loggerMu.Unlock()

	if l, ok := loggers[name]; ok {
		return l
	}

	l := &Logger{
		name: name,
		levels: map[Destination]Level{
			DestConsole: LevelInfo,
			DestFile:    LevelInfo,
			DestSyslog:  LevelInfo,
		},
		logger:    log.New(os.Stderr, "", 0),
		startTime: time.Now(),
	}
	loggers[name] = l
	return l
}

// Init initializes the logger.
func (l *Logger) Init() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.initialized = true
	l.startTime = time.Now()
}

// SetLevel sets the log level for a destination.
func (l *Logger) SetLevel(dest Destination, level Level) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.levels[dest] = level
}

// SetOutput sets the output writer for the console logger.
func (l *Logger) SetOutput(w io.Writer) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.logger = log.New(w, "", 0)
}

// SetFile sets the log file.
func (l *Logger) SetFile(path string) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.file != nil {
		l.file.Close()
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}

	l.file = f
	l.fileLogger = log.New(f, "", 0)
	return nil
}

// Close closes any open file handles.
func (l *Logger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.file != nil {
		err := l.file.Close()
		l.file = nil
		l.fileLogger = nil
		return err
	}
	return nil
}

func (l *Logger) log(level Level, format string, args ...interface{}) {
	l.mu.RLock()
	if !l.initialized {
		l.mu.RUnlock()
		return
	}

	consoleLevel := l.levels[DestConsole]
	fileLevel := l.levels[DestFile]
	l.mu.RUnlock()

	if level < consoleLevel && level < fileLevel {
		return
	}

	l.mu.Lock()
	msgNum := l.msgNum
	l.msgNum++
	l.mu.Unlock()

	timestamp := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	msg := fmt.Sprintf(format, args...)
	logLine := fmt.Sprintf("%s|%05d|%s|%s|%s", timestamp, msgNum, l.name, level.String(), msg)

	l.mu.RLock()
	defer l.mu.RUnlock()

	if level >= consoleLevel && l.logger != nil {
		l.logger.Println(logLine)
	}

	if level >= fileLevel && l.fileLogger != nil {
		l.fileLogger.Println(logLine)
	}
}

// Debug logs a debug message.
func (l *Logger) Debug(format string, args ...interface{}) {
	l.log(LevelDebug, format, args...)
}

// Info logs an info message.
func (l *Logger) Info(format string, args ...interface{}) {
	l.log(LevelInfo, format, args...)
}

// Warn logs a warning message.
func (l *Logger) Warn(format string, args ...interface{}) {
	l.log(LevelWarn, format, args...)
}

// Error logs an error message.
func (l *Logger) Error(format string, args ...interface{}) {
	l.log(LevelError, format, args...)
}

// Fatal logs a fatal message.
func (l *Logger) Fatal(format string, args ...interface{}) {
	l.log(LevelFatal, format, args...)
}

// DebugEnabled returns true if debug logging is enabled.
func (l *Logger) DebugEnabled() bool {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.levels[DestConsole] <= LevelDebug || l.levels[DestFile] <= LevelDebug
}

// Global logging functions using the default logger.

// Debug logs a debug message to the default logger.
func Debug(format string, args ...interface{}) {
	defaultLogger.Debug(format, args...)
}

// Info logs an info message to the default logger.
func Info(format string, args ...interface{}) {
	defaultLogger.Info(format, args...)
}

// Warn logs a warning message to the default logger.
func Warn(format string, args ...interface{}) {
	defaultLogger.Warn(format, args...)
}

// Error logs an error message to the default logger.
func Error(format string, args ...interface{}) {
	defaultLogger.Error(format, args...)
}

// Fatal logs a fatal message to the default logger.
func Fatal(format string, args ...interface{}) {
	defaultLogger.Fatal(format, args...)
}

// SetLevel sets the log level for a destination on the default logger.
func SetLevel(dest Destination, level Level) {
	defaultLogger.SetLevel(dest, level)
}
