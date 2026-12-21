/******************************************************************************
 * Copyright (c) 2025-2026 Tenebris Technologies Inc.                         *
 * Please see LICENSE file for details.                                       *
 ******************************************************************************/

package fusion

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.bison9.com/agent/toolspec"
)

// failureTestCommand runs executable with the argument "script" (for
// /bin/sh, "-c" is given first), with the given timeout in seconds.
func failureTestCommand(executable string, timeout int) CommandConfig {
	params := []ParameterConfig{
		{Name: "executable", Type: ParameterTypeString, Location: ParameterLocationControl, Default: executable, Static: true},
		{Name: "timeout", Type: ParameterTypeInteger, Location: ParameterLocationControl, Default: timeout, Static: true},
	}
	if executable == "/bin/sh" {
		params = append(params,
			ParameterConfig{Name: "flag", Type: ParameterTypeString, Location: ParameterLocationArgument, Default: "-c", Static: true})
	}
	params = append(params,
		ParameterConfig{Name: "script", Type: ParameterTypeString, Location: ParameterLocationArgument})
	return CommandConfig{
		ID:          "run",
		Name:        "run",
		Description: "run a script",
		Document:    &CommandDocumentConfig{Filename: "out.txt"},
		Parameters:  params,
	}
}

func TestCommandFailureIsAnError(t *testing.T) {
	notExecutable := filepath.Join(t.TempDir(), "plain.txt")
	require.NoError(t, os.WriteFile(notExecutable, []byte("echo hi\n"), 0o600))

	tests := []struct {
		name       string
		executable string
		timeout    int
		script     string
		wantText   []string // each must appear in the error text
		wantExit   int
		wantSignal string
		wantTimed  bool
		wantCause  bool
	}{
		{
			name: "non-zero exit", executable: "/bin/sh", timeout: 10,
			script:   "echo partial; echo broken >&2; exit 3",
			wantText: []string{"command exited with code 3", "Exit Code: 3", "--- stdout ---\npartial\n", "--- stderr ---\nbroken\n"},
			wantExit: 3,
		},
		{
			name: "missing executable", executable: "/nonexistent/bin/tool", timeout: 10,
			wantText:  []string{"command could not be started", "/nonexistent/bin/tool", "Exit Code: -1"},
			wantExit:  -1,
			wantCause: true,
		},
		{
			name: "not executable", executable: notExecutable, timeout: 10,
			wantText:  []string{"command could not be started", "permission denied"},
			wantExit:  -1,
			wantCause: true,
		},
		{
			name: "killed by a signal", executable: "/bin/sh", timeout: 10,
			script:     "echo before; kill -KILL $$",
			wantText:   []string{"command was killed by signal 9 (killed)", "Signal: 9 (killed)", "--- stdout ---\nbefore\n"},
			wantExit:   -1,
			wantSignal: "9 (killed)",
		},
		{
			name: "timeout", executable: "/bin/sh", timeout: 1,
			script:    "echo started; exec sleep 10",
			wantText:  []string{"command timed out after 1 seconds", "Status: Timed Out", "--- stdout ---\nstarted\n"},
			wantExit:  -1,
			wantTimed: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newDocumentTestFusion(t, failureTestCommand(tt.executable, tt.timeout))
			args := map[string]any{}
			if tt.script != "" {
				args["script"] = tt.script
			}

			check := func(t *testing.T, err error) {
				t.Helper()
				require.Error(t, err)
				var cmdErr *CommandError
				require.ErrorAs(t, err, &cmdErr)
				assert.Equal(t, tt.wantExit, cmdErr.ExitCode)
				assert.Equal(t, tt.wantSignal, cmdErr.Signal)
				assert.Equal(t, tt.wantTimed, cmdErr.TimedOut)
				assert.Equal(t, tt.wantCause, cmdErr.Cause != nil)
				for _, want := range tt.wantText {
					assert.Contains(t, err.Error(), want)
				}
			}

			// The MCP transports report the handler's error as an error
			// result whose text is err.Error().
			text, err := findGlobalTool(t, f, "reports_run").Handler(args)
			check(t, err)
			assert.Empty(t, text)

			// An embedding host sees an error result, and no document.
			def := findToolSpec(f.ToolSpecDefinitions("tenant"), "reports_run")
			require.NotNil(t, def)
			res, err := def.Handler(&toolspec.ToolCall{Ctx: context.Background(), Args: args})
			check(t, err)
			assert.True(t, res.IsError)
			assert.Equal(t, err, res.Err)
			assert.Empty(t, res.Documents)
		})
	}
}

func TestCommandSuccessIsUnchanged(t *testing.T) {
	f := newDocumentTestFusion(t, failureTestCommand("/bin/sh", 10))
	args := map[string]any{"script": "echo fine; echo note >&2"}

	text, err := findGlobalTool(t, f, "reports_run").Handler(args)
	require.NoError(t, err)
	assert.Contains(t, text, "Exit Code: 0\n")
	assert.Contains(t, text, "Status: Success\n")
	assert.Contains(t, text, "--- stdout ---\nfine\n")
	assert.Contains(t, text, "--- stderr ---\nnote\n")

	def := findToolSpec(f.ToolSpecDefinitions("tenant"), "reports_run")
	require.NotNil(t, def)
	res, err := def.Handler(&toolspec.ToolCall{Ctx: context.Background(), Args: args})
	require.NoError(t, err)
	assert.False(t, res.IsError)
	require.Len(t, res.Documents, 1)
	assert.Equal(t, "fine\n", string(res.Documents[0].Data))
}
