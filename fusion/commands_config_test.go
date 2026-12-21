/******************************************************************************
 * Copyright (c) 2025-2026 Tenebris Technologies Inc.                         *
 * Please see LICENSE file for details.                                       *
 ******************************************************************************/

package fusion

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.bison9.com/mcpfusion/global"
)

// shippedCommandTool loads the shipped commands.json and returns the named
// tool.
func shippedCommandTool(t *testing.T, name string) global.ToolDefinition {
	t.Helper()
	f, err := New(WithLogger(newTestLogger(t)), WithJSONConfig("../configs/commands.json"))
	require.NoError(t, err)
	for _, tool := range f.RegisterTools() {
		if tool.Name == name {
			return tool
		}
	}
	t.Fatalf("tool %s not found in configs/commands.json", name)
	return global.ToolDefinition{}
}

// TestShippedCommandsConfig runs every tool in the shipped commands.json end
// to end with safe inputs, so the example stays correct on this platform.
func TestShippedCommandsConfig(t *testing.T) {
	tests := []struct {
		name    string
		tool    string
		args    map[string]any
		want    []string
		wantErr string
	}{
		{
			name: "uptime",
			tool: "examples_uptime",
			args: map[string]any{},
			want: []string{"Exit Code: 0", "load average"},
		},
		{
			name: "date in the server's zone",
			tool: "examples_date",
			args: map[string]any{},
			want: []string{"Exit Code: 0"},
		},
		{
			name: "date in a zone from the enum",
			tool: "examples_date",
			args: map[string]any{"TZ": "UTC"},
			want: []string{"Exit Code: 0", "UTC"},
		},
		{
			name:    "date in a zone outside the enum",
			tool:    "examples_date",
			args:    map[string]any{"TZ": "Mars/Olympus"},
			wantErr: "validation failed for parameter TZ: value must be one of",
		},
		{
			name: "disk usage of /",
			tool: "examples_disk_usage",
			args: map[string]any{},
			want: []string{"Exit Code: 0", "/\n"},
		},
		{
			name:    "disk usage refuses a caller's options",
			tool:    "examples_disk_usage",
			args:    map[string]any{"options": []any{"/etc"}},
			wantErr: "validation failed for argument options: not a parameter of this tool",
		},
		{
			name: "echo words",
			tool: "examples_echo",
			args: map[string]any{"words": []any{"hello", "$(id)", ";", "world"}},
			want: []string{"Exit Code: 0", "hello $(id) ; world"},
		},
		{
			name: "word count of lines",
			tool: "examples_word_count",
			args: map[string]any{"count": "-l", "text": "one\ntwo\nthree\n"},
			want: []string{"Exit Code: 0", "3"},
		},
		{
			name: "word count of everything",
			tool: "examples_word_count",
			args: map[string]any{"text": "one two\n"},
			want: []string{"Exit Code: 0", "1", "2", "8"},
		},
		{
			name:    "word count with a count outside the enum",
			tool:    "examples_word_count",
			args:    map[string]any{"count": "--files0-from=/etc/passwd", "text": "x"},
			wantErr: "validation failed for parameter count: value must be one of",
		},
		{
			name:    "word count without text",
			tool:    "examples_word_count",
			args:    map[string]any{"count": "-l"},
			wantErr: "validation failed for parameter text: parameter is required",
		},
		{
			name:    "word count with empty text",
			tool:    "examples_word_count",
			args:    map[string]any{"text": ""},
			wantErr: "validation failed for parameter text: parameter is required",
		},
		{
			name: "search finds a line",
			tool: "examples_search_text",
			args: map[string]any{"phrase": "b.c", "text": "abc\nb.c here\n"},
			want: []string{"Exit Code: 0", "b.c here"},
		},
		{
			name: "search with no match is a success",
			tool: "examples_search_text",
			args: map[string]any{"phrase": "absent", "text": "abc\n"},
			want: []string{"Exit Code: 1", "Status: Success"},
		},
		{
			name: "search phrase that looks like an option",
			tool: "examples_search_text",
			args: map[string]any{"phrase": "-v", "text": "keep -v here\nother\n"},
			want: []string{"Exit Code: 0", "keep -v here"},
		},
		{
			name:    "search phrase over two lines",
			tool:    "examples_search_text",
			args:    map[string]any{"phrase": "a\nb", "text": "a\n"},
			wantErr: "validation failed for parameter phrase: value does not match pattern",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tool := shippedCommandTool(t, tt.tool)
			result, err := tool.Handler(tt.args)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			for _, want := range tt.want {
				assert.Contains(t, result, want)
			}
		})
	}
}

// TestShippedCommandConfigsAreRestricted checks every shipped configuration
// that defines command tools: no caller may choose the executable, and no
// tool runs through a shell.
func TestShippedCommandConfigsAreRestricted(t *testing.T) {
	paths, err := filepath.Glob("../configs/*.json")
	require.NoError(t, err)
	examples, err := filepath.Glob("../configs/examples/*.json")
	require.NoError(t, err)
	paths = append(paths, examples...)

	checked := 0
	for _, path := range paths {
		if strings.HasSuffix(path, "schema.json") {
			continue
		}
		cfg, err := LoadConfigFromFile(path)
		require.NoError(t, err, path)
		for groupID, group := range cfg.Commands {
			for _, cmd := range group.Commands {
				tool := filepath.Base(path) + ": " + groupID + "_" + cmd.ID
				checked++
				hasExecutable := false
				for _, param := range cmd.Parameters {
					if param.Location != ParameterLocationControl {
						continue
					}
					switch param.Name {
					case "executable":
						hasExecutable = true
						assert.True(t, param.Static, "%s: executable must be static", tool)
					case "use_shell":
						assert.True(t, param.Static, "%s: use_shell must be static", tool)
						assert.NotEqual(t, true, param.Default, "%s: use_shell must not be true", tool)
					case "shell_interpreter":
						t.Errorf("%s: shell_interpreter must not be set", tool)
					}
				}
				assert.True(t, hasExecutable, "%s: executable must be set", tool)
			}
		}
	}
	assert.NotZero(t, checked, "no shipped command tools found")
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
