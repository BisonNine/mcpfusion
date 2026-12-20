/******************************************************************************
 * Copyright (c) 2025-2026 Tenebris Technologies Inc.                         *
 * Please see LICENSE file for details.                                       *
 ******************************************************************************/

package fusion

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.bison9.com/agent/toolspec"

	"go.bison9.com/mcpfusion/global"
)

// enumTestCommand is a shell command that writes "$style $level" to marker,
// so a test can tell whether it ran and what it received.
func enumTestCommand(marker string) CommandConfig {
	return CommandConfig{
		ID:          "echo",
		Name:        "echo",
		Description: "write the style and level",
		Parameters: []ParameterConfig{
			{Name: "executable", Type: ParameterTypeString, Location: ParameterLocationControl, Default: "/bin/sh", Static: true},
			{Name: "flag", Type: ParameterTypeString, Location: ParameterLocationArgument, Default: "-c", Static: true},
			{Name: "script", Type: ParameterTypeString, Location: ParameterLocationArgument, Static: true,
				Default: `printf '%s %s' "$style" "$level" > "$MARKER"`},
			{Name: "MARKER", Type: ParameterTypeString, Location: ParameterLocationEnvironment, Static: true, Default: marker},
			{Name: "style", Type: ParameterTypeString, Location: ParameterLocationEnvironment, Default: "plain",
				Validation: &ValidationConfig{Enum: []any{"plain", "loud"}}},
			{Name: "level", Type: ParameterTypeNumber, Location: ParameterLocationEnvironment,
				Validation: &ValidationConfig{Enum: []any{float64(1), float64(2)}}},
		},
	}
}

func TestCommandEnum(t *testing.T) {
	tests := []struct {
		name    string
		args    map[string]any
		want    string // marker contents when the command runs
		wantErr string // refusal text when it must not run
	}{
		{name: "allowed value passes unchanged", args: map[string]any{"style": "loud"}, want: "loud "},
		{name: "absent optional uses its default", args: map[string]any{}, want: "plain "},
		{name: "empty string counts as absent", args: map[string]any{"style": ""}, want: "plain "},
		{name: "allowed number", args: map[string]any{"level": float64(2)}, want: "plain 2"},
		{name: "allowed number given as a string", args: map[string]any{"level": "1"}, want: "plain 1"},
		{name: "value outside the enum is refused", args: map[string]any{"style": "weird"},
			wantErr: "validation failed for parameter style: value must be one of: plain, loud (value: weird)"},
		{name: "enum match is case-sensitive", args: map[string]any{"style": "LOUD"},
			wantErr: "validation failed for parameter style: value must be one of: plain, loud (value: LOUD)"},
		{name: "number outside the enum is refused", args: map[string]any{"style": "loud", "level": float64(3)},
			wantErr: "validation failed for parameter level: value must be one of: 1, 2 (value: 3)"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			marker := filepath.Join(t.TempDir(), "ran")
			f := newDocumentTestFusion(t, enumTestCommand(marker))
			def := findToolSpec(f.ToolSpecDefinitions("tenant"), "reports_echo")
			require.NotNil(t, def)

			res, err := def.Handler(&toolspec.ToolCall{Ctx: context.Background(), Args: tt.args})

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

func TestCommandEnum_GlobalHandlerRefuses(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "ran")
	f := newDocumentTestFusion(t, enumTestCommand(marker))

	_, err := findGlobalTool(t, f, "reports_echo").Handler(map[string]any{"style": "weird"})
	require.Error(t, err)
	var verr *ValidationError
	require.ErrorAs(t, err, &verr)
	assert.Equal(t, "enum", verr.Rule)
	_, statErr := os.Stat(marker)
	assert.True(t, os.IsNotExist(statErr), "the command must not run")
}

func TestEndpointEnum(t *testing.T) {
	tests := []struct {
		name      string
		args      map[string]any
		wantQuery string
		wantErr   string
	}{
		{name: "allowed value passes unchanged", args: map[string]any{"style": "loud"}, wantQuery: "style=loud"},
		{name: "absent optional uses its default", args: map[string]any{}, wantQuery: "style=plain"},
		{name: "allowed number", args: map[string]any{"level": float64(2)}, wantQuery: "level=2&style=plain"},
		{name: "value outside the enum is refused", args: map[string]any{"style": "weird"},
			wantErr: "validation failed for parameter style: value must be one of: plain, loud (value: weird)"},
		{name: "enum match is case-sensitive", args: map[string]any{"style": "Loud"},
			wantErr: "validation failed for parameter style: value must be one of: plain, loud (value: Loud)"},
		{name: "number outside the enum is refused", args: map[string]any{"level": float64(3)},
			wantErr: "validation failed for parameter level: value must be one of: 1, 2 (value: 3)"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var requests atomic.Int32
			var gotQuery atomic.Value
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				gotQuery.Store(r.URL.RawQuery)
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
							ID: "echo", Name: "Echo", Description: "echo", Method: "GET", Path: "/echo",
							Parameters: []ParameterConfig{
								{Name: "style", Type: ParameterTypeString, Location: ParameterLocationQuery, Default: "plain",
									Validation: &ValidationConfig{Enum: []any{"plain", "loud"}}},
								{Name: "level", Type: ParameterTypeNumber, Location: ParameterLocationQuery,
									Validation: &ValidationConfig{Enum: []any{float64(1), float64(2)}}},
							},
							Response: ResponseConfig{Type: ResponseTypeText},
						}},
					},
				},
			}))
			require.NoError(t, err)
			svc := f.Service("test")
			handler := NewHTTPHandler(f, svc, svc.EndpointByID("echo"))
			ctx := context.WithValue(context.Background(), global.TenantContextKey,
				&TenantContext{TenantHash: "tenant-test", ServiceName: "test"})

			_, err = handler.Handle(ctx, tt.args)

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Equal(t, tt.wantErr, err.Error())
				assert.Zero(t, requests.Load(), "no request may be sent")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, int32(1), requests.Load())
			assert.Equal(t, tt.wantQuery, gotQuery.Load())
		})
	}
}
