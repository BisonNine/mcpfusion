/******************************************************************************
 * Copyright (c) 2025-2026 Tenebris Technologies Inc.                         *
 * Please see LICENSE file for details.                                       *
 ******************************************************************************/

package fusion

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.bison9.com/agent/toolspec"
)

// exitCodesTestCommand is failureTestCommand with success_exit_codes set to
// codes (a JSON-decoded list).
func exitCodesTestCommand(codes []any) CommandConfig {
	cmd := failureTestCommand("/bin/sh", 10)
	cmd.Parameters = append(cmd.Parameters, ParameterConfig{Name: "success_exit_codes", Type: ParameterTypeArray,
		Location: ParameterLocationControl, Default: codes, Static: true})
	return cmd
}

func TestCommandSuccessExitCodes(t *testing.T) {
	tests := []struct {
		name     string
		codes    []any
		script   string
		wantOK   bool
		wantText []string // in the result text, or in the error text
	}{
		{name: "listed code is a success", codes: []any{float64(5)}, script: "echo found; exit 5", wantOK: true,
			wantText: []string{"Exit Code: 5\n", "Status: Success\n", "--- stdout ---\nfound\n"}},
		{name: "zero is a success when not listed", codes: []any{float64(5)}, script: "echo fine", wantOK: true,
			wantText: []string{"Exit Code: 0\n", "Status: Success\n"}},
		{name: "unlisted code is an error", codes: []any{float64(5)}, script: "exit 3",
			wantText: []string{"command exited with code 3", "Status: Failed"}},
		{name: "a signal is an error even when its code would be listed", codes: []any{float64(5), float64(137)},
			script: "kill -KILL $$", wantText: []string{"command was killed by signal 9 (killed)"}},
		{name: "no setting keeps zero only", codes: nil, script: "exit 5",
			wantText: []string{"command exited with code 5"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := failureTestCommand("/bin/sh", 10)
			if tt.codes != nil {
				cmd = exitCodesTestCommand(tt.codes)
			}
			f := newDocumentTestFusion(t, cmd)
			def := findToolSpec(f.ToolSpecDefinitions("tenant"), "reports_run")
			require.NotNil(t, def)
			res, err := def.Handler(&toolspec.ToolCall{Ctx: context.Background(), Args: map[string]any{"script": tt.script}})

			if !tt.wantOK {
				require.Error(t, err)
				assert.True(t, res.IsError)
				assert.Empty(t, res.Documents)
				for _, want := range tt.wantText {
					assert.Contains(t, err.Error(), want)
				}
				return
			}
			require.NoError(t, err)
			assert.False(t, res.IsError)
			for _, want := range tt.wantText {
				assert.Contains(t, res.ForLLM, want)
			}
		})
	}
}

func TestCommandSuccessExitCodes_DocumentForAListedCode(t *testing.T) {
	f := newDocumentTestFusion(t, exitCodesTestCommand([]any{float64(5)}))
	def := findToolSpec(f.ToolSpecDefinitions("tenant"), "reports_run")
	require.NotNil(t, def)
	res, err := def.Handler(&toolspec.ToolCall{Ctx: context.Background(), Args: map[string]any{"script": "echo report; exit 5"}})
	require.NoError(t, err)
	require.Len(t, res.Documents, 1)
	assert.Equal(t, "report\n", string(res.Documents[0].Data))
}

func TestCommandSuccessExitCodes_CallerCannotSetIt(t *testing.T) {
	f := newDocumentTestFusion(t, failureTestCommand("/bin/sh", 10))
	_, err := findGlobalTool(t, f, "reports_run").Handler(map[string]any{
		"script": "exit 5", "success_exit_codes": []any{float64(5)}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "validation failed for argument success_exit_codes: not a parameter of this tool")

	// Configured, it is static: a caller naming it is refused too.
	f = newDocumentTestFusion(t, exitCodesTestCommand([]any{float64(5)}))
	_, err = findGlobalTool(t, f, "reports_run").Handler(map[string]any{
		"script": "exit 3", "success_exit_codes": []any{float64(3)}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "validation failed for argument success_exit_codes: not a parameter of this tool")
}

func TestConfigSuccessExitCodes(t *testing.T) {
	param := func(body string) string {
		return `{"name": "success_exit_codes", "location": "control", ` + body + `}`
	}
	tests := []struct {
		name    string
		param   string
		wantErr string // empty when the configuration must load
	}{
		{"valid", param(`"type": "array", "static": true, "default": [1, 5, 255]`), ""},
		{"empty list", param(`"type": "array", "static": true, "default": []`), ""},
		{"not static", param(`"type": "array", "default": [5]`),
			`parameter success_exit_codes: must be "static": true`},
		{"no default", param(`"type": "array", "static": true`),
			`parameter success_exit_codes: default must be a list of exit codes`},
		{"not a list", param(`"type": "array", "static": true, "default": 5`),
			`parameter success_exit_codes: default must be a list of exit codes`},
		{"out of range", param(`"type": "array", "static": true, "default": [5, 256]`),
			`parameter success_exit_codes: 256 is not an exit code (an integer from 0 to 255)`},
		{"negative", param(`"type": "array", "static": true, "default": [-1]`),
			`parameter success_exit_codes: -1 is not an exit code (an integer from 0 to 255)`},
		{"fraction", param(`"type": "array", "static": true, "default": [1.5]`),
			`parameter success_exit_codes: 1.5 is not an exit code (an integer from 0 to 255)`},
		{"string", param(`"type": "array", "static": true, "default": ["5"]`),
			`parameter success_exit_codes: "5" is not an exit code (an integer from 0 to 255)`},
		{"wrong type", param(`"type": "string", "static": true, "default": [5]`),
			`parameter success_exit_codes: type must be "array"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := LoadConfigFromJSON([]byte(commandConfigJSON(tt.param)), "test.json")
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), "command tools_run: "+tt.wantErr)
		})
	}
}
