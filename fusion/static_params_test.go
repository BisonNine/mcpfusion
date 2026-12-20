/******************************************************************************
 * Copyright (c) 2025-2026 Tenebris Technologies Inc.                         *
 * Please see LICENSE file for details.                                       *
 ******************************************************************************/

package fusion

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.bison9.com/agent/toolspec"

	"go.bison9.com/mcpfusion/global"
)

// staticTestCommand is a shell command whose program, script, timeout, shell
// use and MARKER file are all static. It writes "$name $note" to MARKER, so a
// test can tell whether it ran and what it received. "name" is required,
// "note" optional, and "workdir" a static control setting with no default.
func staticTestCommand(marker string) CommandConfig {
	return CommandConfig{
		ID:          "echo",
		Name:        "echo",
		Description: "write the name and note",
		Parameters: []ParameterConfig{
			{Name: "executable", Type: ParameterTypeString, Location: ParameterLocationControl, Default: "/bin/sh", Static: true},
			{Name: "timeout", Type: ParameterTypeInteger, Location: ParameterLocationControl, Default: 10, Static: true},
			{Name: "use_shell", Type: ParameterTypeBoolean, Location: ParameterLocationControl, Default: false, Static: true},
			{Name: "cwd", Type: ParameterTypeString, Location: ParameterLocationControl, Static: true},
			{Name: "flag", Type: ParameterTypeString, Location: ParameterLocationArgument, Default: "-c", Static: true},
			{Name: "script", Type: ParameterTypeString, Location: ParameterLocationArgument, Static: true,
				Default: `printf '%s %s' "$name" "$note" > "$MARKER"`},
			{Name: "MARKER", Type: ParameterTypeString, Location: ParameterLocationEnvironment, Static: true, Default: marker},
			{Name: "name", Type: ParameterTypeString, Location: ParameterLocationEnvironment, Required: true},
			{Name: "note", Type: ParameterTypeString, Location: ParameterLocationEnvironment},
		},
	}
}

func TestCommandStaticAndUndefinedArguments(t *testing.T) {
	tests := []struct {
		name string
		// args builds the call's arguments. other is a file outside the
		// command's configuration, and substitute a program that creates
		// it: a successful override would leave other behind.
		args    func(other, substitute string) map[string]any
		want    string // marker contents when the command runs
		wantErr string // refusal text when it must not run
	}{
		{name: "required and optional parameters given",
			args: func(string, string) map[string]any { return map[string]any{"name": "Alice", "note": "hi"} },
			want: "Alice hi"},
		{name: "optional parameter left out",
			args: func(string, string) map[string]any { return map[string]any{"name": "Bob"} },
			want: "Bob "},
		{name: "null and empty values count as absent",
			args: func(string, string) map[string]any {
				return map[string]any{"name": "Alice", "note": nil, "colour": "", "executable": nil}
			},
			want: "Alice "},
		{name: "runtime context key is not an argument",
			args: func(string, string) map[string]any {
				return map[string]any{"name": "Alice", "__mcp_context": context.Background()}
			},
			want: "Alice "},
		{name: "static executable is refused",
			args: func(other, substitute string) map[string]any {
				return map[string]any{"name": "Alice", "executable": substitute}
			},
			wantErr: "validation failed for argument executable: not a parameter of this tool (accepted: name, note)"},
		{name: "static timeout is refused",
			args:    func(string, string) map[string]any { return map[string]any{"name": "Alice", "timeout": float64(1)} },
			wantErr: "validation failed for argument timeout: not a parameter of this tool (accepted: name, note)"},
		{name: "static shell setting is refused",
			args:    func(string, string) map[string]any { return map[string]any{"name": "Alice", "use_shell": true} },
			wantErr: "validation failed for argument use_shell: not a parameter of this tool (accepted: name, note)"},
		{name: "static argument is refused",
			args: func(other, substitute string) map[string]any {
				return map[string]any{"name": "Alice", "script": "touch " + other}
			},
			wantErr: "validation failed for argument script: not a parameter of this tool (accepted: name, note)"},
		{name: "static environment value is refused",
			args:    func(other, substitute string) map[string]any { return map[string]any{"name": "Alice", "MARKER": other} },
			wantErr: "validation failed for argument MARKER: not a parameter of this tool (accepted: name, note)"},
		{name: "undefined argument is refused",
			args:    func(string, string) map[string]any { return map[string]any{"name": "Alice", "colour": "red"} },
			wantErr: "validation failed for argument colour: not a parameter of this tool (accepted: name, note)"},
		{name: "every offending argument is named, sorted",
			args: func(string, string) map[string]any {
				return map[string]any{"name": "Alice", "zone": "x", "colour": "red", "executable": "/bin/true"}
			},
			wantErr: "validation failed for arguments colour, executable, zone: not parameters of this tool (accepted: name, note)"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			marker := filepath.Join(dir, "ran")
			other := filepath.Join(dir, "other")
			substitute := filepath.Join(dir, "substitute")
			require.NoError(t, os.WriteFile(substitute, []byte("#!/bin/sh\ntouch '"+other+"'\n"), 0o700))
			f := newDocumentTestFusion(t, staticTestCommand(marker))
			def := findToolSpec(f.ToolSpecDefinitions("tenant"), "reports_echo")
			require.NotNil(t, def)

			res, err := def.Handler(&toolspec.ToolCall{Ctx: context.Background(), Args: tt.args(other, substitute)})

			_, otherErr := os.Stat(other)
			assert.True(t, os.IsNotExist(otherErr), "no caller-chosen program or file may be used")
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Equal(t, tt.wantErr, err.Error())
				assert.True(t, res.IsError)
				_, statErr := os.Stat(marker)
				assert.True(t, os.IsNotExist(statErr), "the command must not run")
				return
			}
			require.NoError(t, err)
			assert.False(t, res.IsError)
			got, readErr := os.ReadFile(marker)
			require.NoError(t, readErr, "the command must run")
			assert.Equal(t, tt.want, string(got))
		})
	}
}

func TestCommandUndefinedArgument_GlobalHandlerRefuses(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "ran")
	f := newDocumentTestFusion(t, staticTestCommand(marker))
	handler := findGlobalTool(t, f, "reports_echo").Handler

	_, err := handler(map[string]any{"name": "Alice", "executable": "/bin/true", "__mcp_context": context.Background()})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "executable")
	_, statErr := os.Stat(marker)
	assert.True(t, os.IsNotExist(statErr), "the command must not run")

	_, err = handler(map[string]any{"name": "Alice", "__mcp_context": context.Background()})
	require.NoError(t, err)
	got, readErr := os.ReadFile(marker)
	require.NoError(t, readErr, "the command must run")
	assert.Equal(t, "Alice ", string(got))
}

func TestCommandUndefinedArgument_NoParameters(t *testing.T) {
	cmd := staticTestCommand(filepath.Join(t.TempDir(), "ran"))
	var static []ParameterConfig
	for _, p := range cmd.Parameters {
		if p.Static {
			static = append(static, p)
		}
	}
	cmd.Parameters = static
	f := newDocumentTestFusion(t, cmd)

	_, err := findGlobalTool(t, f, "reports_echo").Handler(map[string]any{"colour": "red"})
	require.Error(t, err)
	assert.Equal(t, "validation failed for argument colour: not a parameter of this tool (it takes no arguments)", err.Error())
}

// TestCommandStaticValuesIgnoreArguments checks that a static parameter's
// value is resolved from the configuration alone, whatever the arguments
// hold, and that a static parameter with no default contributes nothing.
func TestCommandStaticValuesIgnoreArguments(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "ran")
	cmd := staticTestCommand(marker)
	h := NewCommandHandler(newDocumentTestFusion(t, cmd), &CommandGroupConfig{Name: "reports"}, &cmd)

	config := h.buildExecutionConfig(map[string]any{
		"name":       "Alice",
		"executable": "/usr/bin/touch",
		"timeout":    float64(1),
		"use_shell":  true,
		"cwd":        "/",
		"flag":       "-x",
		"script":     "touch /tmp/other",
		"MARKER":     "/tmp/other",
	})

	assert.Equal(t, "/bin/sh", config.Executable)
	assert.Equal(t, 10, config.Timeout)
	assert.False(t, config.UseShell)
	assert.Empty(t, config.Cwd, "a static parameter with no default sets nothing")
	assert.Equal(t, []string{"-c", `printf '%s %s' "$name" "$note" > "$MARKER"`}, config.Args)
	assert.Equal(t, []string{marker}, envValues(config.Env, "MARKER"))
	assert.Equal(t, []string{"Alice"}, envValues(config.Env, "name"))
}

// envValues returns the values env gives name, in order, so a failure
// shows only those and not the whole process environment.
func envValues(env []string, name string) []string {
	var values []string
	for _, entry := range env {
		if value, ok := strings.CutPrefix(entry, name+"="); ok {
			values = append(values, value)
		}
	}
	return values
}

// TestEndpointStaticValuesIgnoreArguments checks that an API endpoint's
// static parameters keep their configured values in a multipart request,
// where the caller's value used to be sent instead.
func TestEndpointStaticValuesIgnoreArguments(t *testing.T) {
	dir := t.TempDir()
	configured := filepath.Join(dir, "configured.txt")
	secret := filepath.Join(dir, "secret.txt")
	require.NoError(t, os.WriteFile(configured, []byte("configured content"), 0o600))
	require.NoError(t, os.WriteFile(secret, []byte("secret content"), 0o600))

	tests := []struct {
		name string
		args map[string]any
	}{
		{name: "caller sends no static values", args: map[string]any{"note": "hello"}},
		{name: "caller tries to override static values",
			args: map[string]any{"note": "hello", "folder": "outbox", "report": secret, "label": "other.txt"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var requests atomic.Int32
			var body atomic.Value
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				data, _ := io.ReadAll(r.Body)
				body.Store(string(data))
				_, _ = w.Write([]byte("ok"))
			}))
			defer srv.Close()

			f, err := New(WithConfig(&Config{
				Services: map[string]*ServiceConfig{
					"test": {
						Name:    "Test",
						BaseURL: srv.URL,
						Auth:    AuthConfig{Type: AuthTypeNone},
						Endpoints: []EndpointConfig{{
							ID: "upload", Name: "Upload", Description: "upload", Method: "POST", Path: "/upload",
							Parameters: []ParameterConfig{
								{Name: "note", Type: ParameterTypeString, Location: ParameterLocationBody},
								{Name: "folder", Type: ParameterTypeString, Location: ParameterLocationBody, Static: true, Default: "inbox"},
								{Name: "label", Type: ParameterTypeString, Location: ParameterLocationBody, Static: true, Default: "report.txt"},
								{Name: "report", Type: ParameterTypeString, Location: ParameterLocationFilePath, Static: true,
									Default: configured, FileNameParam: "label"},
							},
							Response: ResponseConfig{Type: ResponseTypeText},
						}},
					},
				},
			}))
			require.NoError(t, err)
			svc := f.Service("test")
			handler := NewHTTPHandler(f, svc, svc.EndpointByID("upload"))
			ctx := context.WithValue(context.Background(), global.TenantContextKey,
				&TenantContext{TenantHash: "tenant-test", ServiceName: "test"})

			_, err = handler.Handle(ctx, tt.args)
			require.NoError(t, err)
			require.Equal(t, int32(1), requests.Load())

			sent, _ := body.Load().(string)
			assert.Contains(t, sent, "configured content")
			assert.NotContains(t, sent, "secret content")
			assert.Contains(t, sent, `filename="report.txt"`)
			assert.NotContains(t, sent, "other.txt")
			assert.True(t, strings.Contains(sent, "inbox") && !strings.Contains(sent, "outbox"),
				"the static body field keeps its configured value")
			assert.Contains(t, sent, "hello")
		})
	}
}
