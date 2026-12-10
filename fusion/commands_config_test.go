/******************************************************************************
 * Copyright (c) 2025-2026 Tenebris Technologies Inc.                         *
 * Please see LICENSE file for details.                                       *
 ******************************************************************************/

package fusion

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.bison9.com/mcpfusion/global"
)

func TestCommandsConfig_ShellExec(t *testing.T) {
	// Create a test logger
	logger := newTestLogger(t)

	// Load commands.json config
	fusion, err := New(
		WithLogger(logger),
		WithJSONConfig("../configs/commands.json"),
	)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if fusion.config == nil {
		t.Fatal("Failed to load commands.json config")
	}

	// Get registered tools
	tools := fusion.RegisterTools()

	// Find general_commands_exec tool
	var execTool *global.ToolDefinition
	for i := range tools {
		if tools[i].Name == "general_commands_exec" {
			execTool = &tools[i]
			break
		}
	}

	if execTool == nil {
		t.Fatal("general_commands_exec tool not found")
	}

	// Test basic execution
	result, err := execTool.Handler(map[string]any{
		"command": "echo 'test123'",
	})

	if err != nil {
		t.Fatalf("Execution failed: %v", err)
	}

	if !strings.Contains(result, "Exit Code: 0") {
		t.Errorf("Expected exit code 0 in result: %s", result)
	}

	if !strings.Contains(result, "test123") {
		t.Errorf("Expected 'test123' in result: %s", result)
	}
}

func TestCommandsConfig_DirectExec(t *testing.T) {
	logger := newTestLogger(t)

	fusion, err := New(
		WithLogger(logger),
		WithJSONConfig("../configs/commands.json"),
	)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	tools := fusion.RegisterTools()

	// Find general_commands_exec_direct tool
	var execTool *global.ToolDefinition
	for i := range tools {
		if tools[i].Name == "general_commands_exec_direct" {
			execTool = &tools[i]
			break
		}
	}

	if execTool == nil {
		t.Fatal("general_commands_exec_direct tool not found")
	}

	// Test execution with arguments
	result, err := execTool.Handler(map[string]any{
		"executable": "/bin/echo",
		"arguments":  []any{"hello", "world"},
	})

	if err != nil {
		t.Fatalf("Execution failed: %v", err)
	}

	if !strings.Contains(result, "Exit Code: 0") {
		t.Errorf("Expected exit code 0 in result: %s", result)
	}

	if !strings.Contains(result, "hello world") {
		t.Errorf("Expected 'hello world' in result: %s", result)
	}
}

func TestCommandsConfig_WithEnvironment(t *testing.T) {
	logger := newTestLogger(t)

	fusion, err := New(
		WithLogger(logger),
		WithJSONConfig("../configs/commands.json"),
	)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	tools := fusion.RegisterTools()

	var execTool *global.ToolDefinition
	for i := range tools {
		if tools[i].Name == "general_commands_exec" {
			execTool = &tools[i]
			break
		}
	}

	if execTool == nil {
		t.Fatal("general_commands_exec tool not found")
	}

	// Test with environment variables
	result, err := execTool.Handler(map[string]any{
		"command": "echo $TEST_VAR",
		"environment": map[string]any{
			"TEST_VAR": "hello_env",
		},
	})

	if err != nil {
		t.Fatalf("Execution failed: %v", err)
	}

	if !strings.Contains(result, "Exit Code: 0") {
		t.Errorf("Expected exit code 0 in result: %s", result)
	}

	if !strings.Contains(result, "hello_env") {
		t.Errorf("Expected 'hello_env' in result: %s", result)
	}
}

func TestCommandsConfig_DirectExecWithStdin(t *testing.T) {
	logger := newTestLogger(t)

	fusion, err := New(
		WithLogger(logger),
		WithJSONConfig("../configs/commands.json"),
	)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	tools := fusion.RegisterTools()

	var execTool *global.ToolDefinition
	for i := range tools {
		if tools[i].Name == "general_commands_exec_direct" {
			execTool = &tools[i]
			break
		}
	}

	if execTool == nil {
		t.Fatal("general_commands_exec_direct tool not found")
	}

	// Test with stdin
	result, err := execTool.Handler(map[string]any{
		"executable": "/bin/cat",
		"stdin":      "stdin test data",
	})

	if err != nil {
		t.Fatalf("Execution failed: %v", err)
	}

	if !strings.Contains(result, "Exit Code: 0") {
		t.Errorf("Expected exit code 0 in result: %s", result)
	}

	if !strings.Contains(result, "stdin test data") {
		t.Errorf("Expected 'stdin test data' in result: %s", result)
	}
}

// newCommandGroupTestFusion builds a Fusion with two command groups and no
// services, for tool naming and group name tests.
func newCommandGroupTestFusion(t *testing.T) *Fusion {
	t.Helper()
	f, err := New(WithConfig(&Config{
		Commands: map[string]*CommandGroupConfig{
			"weather": {
				Name: "Weather",
				Commands: []CommandConfig{
					{ID: "weather", Name: "Weather", Description: "current weather"},
				},
			},
			"net_tools": {
				Name: "Network Tools",
				Commands: []CommandConfig{
					{ID: "ping", Name: "Ping", Description: "ping a host"},
					{ID: "trace_route", Name: "Trace Route", Description: "trace a route"},
				},
			},
		},
	}))
	require.NoError(t, err)
	return f
}

func TestCommandToolNames_UseGroupKey(t *testing.T) {
	f := newCommandGroupTestFusion(t)

	names := make([]string, 0)
	for _, tool := range f.RegisterTools() {
		names = append(names, tool.Name)
	}

	assert.ElementsMatch(t,
		[]string{"weather_weather", "net_tools_ping", "net_tools_trace_route"},
		names)
}

func TestCommandToolSpecGroup_IsGroupKey(t *testing.T) {
	f := newCommandGroupTestFusion(t)
	defs := f.ToolSpecDefinitions("tenant-abc")

	tests := []struct {
		tool  string
		group string
	}{
		{"weather_weather", "weather"},
		{"net_tools_ping", "net_tools"},
		{"net_tools_trace_route", "net_tools"},
	}
	for _, tt := range tests {
		t.Run(tt.tool, func(t *testing.T) {
			def := findToolSpec(defs, tt.tool)
			require.NotNil(t, def)
			assert.Equal(t, tt.group, def.Group)
		})
	}
}

func TestCommandGroupNames(t *testing.T) {
	tests := []struct {
		name   string
		fusion func(t *testing.T) *Fusion
		want   []string
	}{
		{
			name:   "loaded groups",
			fusion: newCommandGroupTestFusion,
			want:   []string{"weather", "net_tools"},
		},
		{
			name: "no command groups",
			fusion: func(t *testing.T) *Fusion {
				f, err := New(WithConfig(&Config{}))
				require.NoError(t, err)
				return f
			},
			want: []string{},
		},
		{
			name: "nil config",
			fusion: func(t *testing.T) *Fusion {
				f, err := New()
				require.NoError(t, err)
				return f
			},
			want: []string{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.fusion(t).CommandGroupNames()
			require.NotNil(t, got)
			assert.ElementsMatch(t, tt.want, got)
		})
	}
}

// prefixRecordingConfig is a config manager that records the native tool
// prefixes Fusion registers.
type prefixRecordingConfig struct {
	config   *Config
	prefixes []string
}

func (p *prefixRecordingConfig) Config() *Config { return p.config }

func (p *prefixRecordingConfig) RegisterNativeToolPrefix(prefix string) {
	p.prefixes = append(p.prefixes, prefix)
}

func TestRegisterTools_RegistersCommandGroupPrefixes(t *testing.T) {
	cm := &prefixRecordingConfig{config: newCommandGroupTestFusion(t).config}
	f, err := New(WithConfigManager(cm))
	require.NoError(t, err)

	f.RegisterTools()

	assert.ElementsMatch(t, []string{"weather", "net_tools"}, cm.prefixes)
}
