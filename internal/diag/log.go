// Package diag logs operator-visible failures without changing returned errors.
package diag

import (
	"sync/atomic"

	"k8s.io/klog/v2"
)

const (
	LevelInfo  = "info"
	LevelDebug = "debug"
)

var debugEnabled atomic.Bool

// SetLevel applies the installation log gate. Unknown values are ignored by the
// caller after ValidLogLevel; only "debug" enables Debug().
func SetLevel(level string) {
	debugEnabled.Store(level == LevelDebug)
}

// DebugEnabled reports whether installation logLevel is debug.
func DebugEnabled() bool {
	return debugEnabled.Load()
}

// Error logs a non-nil error for operators, then returns it unchanged so callers
// can map to closed reasons or continue. Never put secrets in keysAndValues.
func Error(err error, msg string, keysAndValues ...interface{}) error {
	if err == nil {
		return nil
	}
	klog.ErrorS(err, msg, keysAndValues...)
	return err
}

// Note logs an operator-visible failure when there is no underlying error value
// (for example an unexpected HTTP status mapped to a closed reason).
func Note(msg string, keysAndValues ...interface{}) {
	klog.ErrorS(nil, msg, keysAndValues...)
}

// Info logs routine operator progress (state changes, terminal observations).
// Never put secrets in keysAndValues.
func Info(msg string, keysAndValues ...interface{}) {
	klog.InfoS(msg, keysAndValues...)
}

// Debug logs high-frequency reconcile boundaries when logLevel=debug.
// Never put secrets in keysAndValues.
func Debug(msg string, keysAndValues ...interface{}) {
	if !debugEnabled.Load() {
		return
	}
	klog.InfoS(msg, keysAndValues...)
}
