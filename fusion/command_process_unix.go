//go:build unix

/******************************************************************************
 * Copyright (c) 2025-2026 Tenebris Technologies Inc.                         *
 * Please see LICENSE file for details.                                       *
 ******************************************************************************/

package fusion

import (
	"errors"
	"os/exec"
	"syscall"
	"time"
)

// prepareStop starts cmd in its own process group and makes cancelling its
// context stop the whole group: SIGTERM first, then, once grace has passed,
// SIGKILL to the command and its output pipes closed, so a child that
// ignores SIGTERM or keeps the output open cannot hold the call. With no
// grace the group is sent SIGKILL at once. The returned function sends
// SIGKILL to whatever is left of the group; call it after Wait returns when
// the context was cancelled.
func prepareStop(cmd *exec.Cmd, grace time.Duration) (killGroup func()) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	signal := syscall.SIGTERM
	if grace <= 0 {
		signal = syscall.SIGKILL
		// A zero WaitDelay would wait for the pipes without limit.
		grace = 100 * time.Millisecond
	}
	cmd.Cancel = func() error {
		return signalGroup(cmd, signal)
	}
	cmd.WaitDelay = grace
	return func() {
		_ = signalGroup(cmd, syscall.SIGKILL)
	}
}

// signalGroup sends sig to cmd's process group. A group that is already
// gone is not an error.
func signalGroup(cmd *exec.Cmd, sig syscall.Signal) error {
	if cmd.Process == nil {
		return nil
	}
	if err := syscall.Kill(-cmd.Process.Pid, sig); err != nil && !errors.Is(err, syscall.ESRCH) {
		return err
	}
	return nil
}
