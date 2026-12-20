/******************************************************************************
 * Copyright (c) 2025-2026 Tenebris Technologies Inc.                         *
 * Please see LICENSE file for details.                                       *
 ******************************************************************************/

package fusion

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.bison9.com/agent/toolspec"

	"go.bison9.com/mcpfusion/global"
)

// documentTestCommand is a shell command that prints its "text" argument,
// with the given document block (nil for none).
func documentTestCommand(id string, document *CommandDocumentConfig) CommandConfig {
	return CommandConfig{
		ID:          id,
		Name:        id,
		Description: "print text",
		Document:    document,
		Parameters: []ParameterConfig{
			{Name: "executable", Type: ParameterTypeString, Location: ParameterLocationControl, Default: "/bin/sh", Static: true},
			{Name: "flag", Type: ParameterTypeString, Location: ParameterLocationArgument, Default: "-c", Static: true},
			{Name: "script", Type: ParameterTypeString, Location: ParameterLocationArgument, Required: true},
			{Name: "city", Type: ParameterTypeString, Location: ParameterLocationEnvironment, Default: "Toronto"},
		},
	}
}

func newDocumentTestFusion(t *testing.T, commands ...CommandConfig) *Fusion {
	t.Helper()
	f, err := New(WithConfig(&Config{
		Commands: map[string]*CommandGroupConfig{
			"reports": {Name: "Reports", Commands: commands},
		},
	}))
	require.NoError(t, err)
	return f
}

func findGlobalTool(t *testing.T, f *Fusion, name string) global.ToolDefinition {
	t.Helper()
	for _, tool := range f.RegisterTools() {
		if tool.Name == name {
			return tool
		}
	}
	t.Fatalf("tool %s not found", name)
	return global.ToolDefinition{}
}

func TestCommandDocument_ReturnedWithTheText(t *testing.T) {
	f := newDocumentTestFusion(t, documentTestCommand("forecast",
		&CommandDocumentConfig{Filename: "weather-{city}.md", Deliver: "file"}))

	def := findToolSpec(f.ToolSpecDefinitions("tenant"), "reports_forecast")
	require.NotNil(t, def)
	require.NotNil(t, def.Document, "a command with a document block declares it")
	assert.Equal(t, toolspec.DeliverFile, def.Document.Deliver)

	res, err := def.Handler(&toolspec.ToolCall{
		Ctx:  context.Background(),
		Args: map[string]any{"script": "printf '# Forecast\\nSunny\\n'", "city": "New York/../x"},
	})
	require.NoError(t, err)
	require.False(t, res.IsError)

	// The text is complete without the document.
	assert.Contains(t, res.ForLLM, "Exit Code: 0")
	assert.Contains(t, res.ForLLM, "# Forecast")

	require.Len(t, res.Documents, 1)
	doc := res.Documents[0]
	assert.Equal(t, "weather-New-York-x.md", doc.Name, "an argument adds no path to the name")
	assert.Equal(t, "text/markdown", doc.MIMEType)
	assert.Equal(t, "# Forecast\nSunny\n", string(doc.Data), "the document is stdout alone")
}

func TestCommandDocument_NameUsesParameterDefault(t *testing.T) {
	f := newDocumentTestFusion(t, documentTestCommand("forecast",
		&CommandDocumentConfig{Filename: "weather-{city}.md", MimeType: "text/x-custom"}))

	def := findToolSpec(f.ToolSpecDefinitions("tenant"), "reports_forecast")
	require.NotNil(t, def)
	assert.Equal(t, "", def.Document.Deliver, "no deliver leaves the choice to the host")

	res, err := def.Handler(&toolspec.ToolCall{Ctx: context.Background(), Args: map[string]any{"script": "echo hi"}})
	require.NoError(t, err)
	require.Len(t, res.Documents, 1)
	assert.Equal(t, "weather-Toronto.md", res.Documents[0].Name)
	assert.Equal(t, "text/x-custom", res.Documents[0].MIMEType)
}

func TestCommandDocument_NameUsesDateAndDatetime(t *testing.T) {
	saved := documentNow
	documentNow = func() time.Time { return time.Date(2026, 3, 7, 9, 5, 42, 0, time.Local) }
	t.Cleanup(func() { documentNow = saved })

	tests := []struct {
		name     string
		filename string
		extra    *ParameterConfig
		args     map[string]any
		want     string
	}{
		{"date", "weather-{city}-{date}.md", nil, nil, "weather-Toronto-20260307.md"},
		{"datetime", "weather-{datetime}.md", nil, nil, "weather-20260307-0905.md"},
		{"both", "{date}_{datetime}.md", nil, nil, "20260307_20260307-0905.md"},
		{"a parameter called date wins", "weather-{date}.md",
			&ParameterConfig{Name: "date", Type: ParameterTypeString, Location: ParameterLocationEnvironment},
			map[string]any{"date": "tomorrow"}, "weather-tomorrow.md"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := documentTestCommand("forecast", &CommandDocumentConfig{Filename: tt.filename})
			if tt.extra != nil {
				cmd.Parameters = append(cmd.Parameters, *tt.extra)
			}
			assert.Equal(t, tt.want, cmd.documentName(tt.args))
		})
	}
}

func TestCommandDocument_NoneWithoutTheBlock(t *testing.T) {
	f := newDocumentTestFusion(t, documentTestCommand("plain", nil))

	tool := findGlobalTool(t, f, "reports_plain")
	assert.Nil(t, tool.Document)
	assert.Nil(t, tool.DocumentHandler)

	def := findToolSpec(f.ToolSpecDefinitions("tenant"), "reports_plain")
	require.NotNil(t, def)
	assert.Nil(t, def.Document)

	res, err := def.Handler(&toolspec.ToolCall{Ctx: context.Background(), Args: map[string]any{"script": "echo hi"}})
	require.NoError(t, err)
	assert.Contains(t, res.ForLLM, "hi")
	assert.Empty(t, res.Documents)
}

func TestCommandDocument_NoneWhenTheCommandFailsOrIsSilent(t *testing.T) {
	f := newDocumentTestFusion(t, documentTestCommand("forecast",
		&CommandDocumentConfig{Filename: "weather.md"}))
	def := findToolSpec(f.ToolSpecDefinitions("tenant"), "reports_forecast")
	require.NotNil(t, def)

	t.Run("failed", func(t *testing.T) {
		res, err := def.Handler(&toolspec.ToolCall{Ctx: context.Background(), Args: map[string]any{"script": "echo partial; exit 3"}})
		require.Error(t, err)
		assert.True(t, res.IsError)
		assert.Empty(t, res.Documents)
		assert.Contains(t, err.Error(), "Exit Code: 3")
	})
	t.Run("silent", func(t *testing.T) {
		res, err := def.Handler(&toolspec.ToolCall{Ctx: context.Background(), Args: map[string]any{"script": "true"}})
		require.NoError(t, err)
		assert.Empty(t, res.Documents)
		assert.Contains(t, res.ForLLM, "Exit Code: 0")
	})
}

func TestCommandDocument_HandlerTextIsUnchanged(t *testing.T) {
	f := newDocumentTestFusion(t, documentTestCommand("forecast",
		&CommandDocumentConfig{Filename: "weather.md"}))
	tool := findGlobalTool(t, f, "reports_forecast")
	require.NotNil(t, tool.Document)
	require.NotNil(t, tool.DocumentHandler)

	// The plain handler still returns the full text, for hosts and the MCP
	// server that do not use documents.
	text, err := tool.Handler(map[string]any{"script": "echo hello"})
	require.NoError(t, err)
	assert.Contains(t, text, "--- stdout ---\nhello\n")

	docText, docs, err := tool.DocumentHandler(map[string]any{"script": "echo hello"})
	require.NoError(t, err)
	require.Len(t, docs, 1)
	assert.Equal(t, "hello\n", string(docs[0].Data))
	assert.Contains(t, docText, "--- stdout ---\nhello\n")
}

func TestCommandDocument_MIMETypeFromExtension(t *testing.T) {
	for name, want := range map[string]string{
		"a.md":        "text/markdown",
		"a.MD":        "text/markdown",
		"a.csv":       "text/csv",
		"a.json":      "application/json",
		"a":           "application/octet-stream",
		"a.zzunknown": "application/octet-stream",
	} {
		c := CommandConfig{Document: &CommandDocumentConfig{Filename: name}}
		assert.Equal(t, want, c.documentMIMEType(name), name)
	}
}

func TestCommandDocument_Validation(t *testing.T) {
	base := func(d *CommandDocumentConfig) *Config {
		return &Config{Commands: map[string]*CommandGroupConfig{
			"reports": {Name: "Reports", Commands: []CommandConfig{documentTestCommand("forecast", d)}},
		}}
	}
	tests := []struct {
		name    string
		doc     *CommandDocumentConfig
		wantErr string
	}{
		{"no block", nil, ""},
		{"plain name", &CommandDocumentConfig{Filename: "weather.md"}, ""},
		{"placeholder and deliver", &CommandDocumentConfig{Filename: "weather-{city}.md", Deliver: "show"}, ""},
		{"deliver return", &CommandDocumentConfig{Filename: "weather.md", Deliver: "return"}, ""},
		{"no filename", &CommandDocumentConfig{Filename: "  "}, "document.filename is required"},
		{"a path", &CommandDocumentConfig{Filename: "out/weather.md"}, "must be a file name, not a path"},
		{"a windows path", &CommandDocumentConfig{Filename: `out\weather.md`}, "must be a file name, not a path"},
		{"date placeholders", &CommandDocumentConfig{Filename: "weather-{city}-{date}-{datetime}.md"}, ""},
		{"unknown placeholder", &CommandDocumentConfig{Filename: "weather-{town}.md"}, "{town}, which is not a parameter"},
		{"bad deliver", &CommandDocumentConfig{Filename: "weather.md", Deliver: "email"}, `document.deliver "email"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := base(tt.doc).Validate()
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), "reports_forecast")
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestCommandDocument_LoadedFromJSON(t *testing.T) {
	cfg, err := LoadConfigFromJSON([]byte(`{"commands":{"weather":{"name":"Weather","commands":[{
		"id":"weather","name":"Weather","description":"forecast",
		"document":{"filename":"weather-{location}.md","mimeType":"text/markdown","deliver":"file"},
		"parameters":[{"name":"location","type":"string","location":"argument","required":true,"description":"where"}]
	}]}}}`), "")
	require.NoError(t, err)
	doc := cfg.Commands["weather"].Commands[0].Document
	require.NotNil(t, doc)
	assert.Equal(t, CommandDocumentConfig{Filename: "weather-{location}.md", MimeType: "text/markdown", Deliver: "file"}, *doc)

	_, err = LoadConfigFromJSON([]byte(`{"commands":{"weather":{"name":"Weather","commands":[{
		"id":"weather","name":"Weather","description":"forecast",
		"document":{"filename":"weather.md","deliver":"fax"},"parameters":[]
	}]}}}`), "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `document.deliver "fax"`)
}
