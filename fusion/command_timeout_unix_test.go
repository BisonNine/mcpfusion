//go:build unix

/******************************************************************************
 * Copyright (c) 2025-2026 Tenebris Technologies Inc.                         *
 * Please see LICENSE file for details.                                       *
 ******************************************************************************/

package fusion

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// processGone reports whether pid no longer exists, waiting up to a second
// for it to be reaped.
func processGone(pid int) bool {
	deadline := time.Now().Add(time.Second)
	for {
		if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestCommandTimeoutStopsChildrenHoldingOutput(t *testing.T) {
	tests := []struct {
		name   string
		script string // $PIDFILE gets the background child's pid
	}{
		{name: "child holds stdout", script: `echo started; sleep 30 & echo $! > "$PIDFILE"; wait`},
		{name: "child ignores SIGTERM", script: `trap '' TERM; echo started; sleep 30 & echo $! > "$PIDFILE"; wait`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pidFile := filepath.Join(t.TempDir(), "pid")
			const timeout, grace = 1, 1
			executor := NewCommandExecutor()
			start := time.Now()
			result := executor.Execute(context.Background(), ExecutionConfig{
				Executable:      "/bin/sh",
				Args:            []string{"-c", tt.script},
				Env:             append(os.Environ(), "PIDFILE="+pidFile),
				Timeout:         timeout,
				KillGracePeriod: grace,
				CaptureStdout:   true,
				CaptureStderr:   true,
			})
			elapsed := time.Since(start)

			assert.True(t, result.TimedOut)
			assert.Less(t, elapsed, time.Duration(timeout+grace)*time.Second+time.Second,
				"the timeout must not wait for the child to close its output")
			assert.Equal(t, "started\n", result.Stdout, "output written before the timeout is kept")

			data, err := os.ReadFile(pidFile)
			require.NoError(t, err)
			pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
			require.NoError(t, err)
			assert.True(t, processGone(pid), "the background child must not outlive the timeout")
		})
	}
}

func TestCommandTimeoutGracePeriod(t *testing.T) {
	// A command that exits on SIGTERM is not held for the grace period.
	executor := NewCommandExecutor()
	start := time.Now()
	result := executor.Execute(context.Background(), ExecutionConfig{
		Executable:      "/bin/sh",
		Args:            []string{"-c", "exec sleep 30"},
		Timeout:         1,
		KillGracePeriod: 10,
		CaptureStdout:   true,
	})
	assert.True(t, result.TimedOut)
	assert.Less(t, time.Since(start), 3*time.Second)
}
