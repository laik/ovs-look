// Package util provides common utility functions for OVS operations.
package util

import (
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
)

// Common error values.
var (
	ErrEOF        = errors.New("end of file")
	ErrWouldBlock = errors.New("operation would block")
	ErrClosed     = errors.New("connection closed")
)

// ProgramName is the name of the current program.
var ProgramName = filepath.Base(os.Args[0])

// messageID is a global message counter.
var messageID uint64

// NextMessageID returns the next unique message ID.
func NextMessageID() uint64 {
	return atomic.AddUint64(&messageID, 1) - 1
}

// Now returns the current time in milliseconds since Unix epoch.
func Now() int64 {
	return time.Now().UnixMilli()
}

// Msec returns the current time in milliseconds.
func Msec() int64 {
	return time.Now().UnixMilli()
}

// AbsPath returns the absolute path of a file, using baseDir if the path is relative.
func AbsPath(baseDir, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(baseDir, path)
}

// Min returns the minimum of two int64 values.
func Min(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

// Max returns the maximum of two int64 values.
func Max(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// MinInt returns the minimum of two int values.
func MinInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// MaxInt returns the maximum of two int values.
func MaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
