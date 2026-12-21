//go:build !unix

/******************************************************************************
 * Copyright (c) 2025-2026 Tenebris Technologies Inc.                         *
 * Please see LICENSE file for details.                                       *
 ******************************************************************************/

package fusion

import (
	"os/exec"
	"time"
)

// prepareStop makes cancelling cmd's context kill the command and, once
// grace has passed, close its output pipes, so a child that keeps the
// output open cannot hold the call. Process groups are not used here.
func prepareStop(cmd *exec.Cmd, grace time.Duration) (killGroup func()) {
	if grace <= 0 {
		grace = 100 * time.Millisecond
	}
	cmd.WaitDelay = grace
	return func() {}
}
