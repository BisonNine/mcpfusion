/******************************************************************************
 * Copyright (c) 2025-2026 Tenebris Technologies Inc.                         *
 * Please see LICENSE file for details.                                       *
 ******************************************************************************/

package fusion

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tenebris-tech/mlogger/testlogger"
	"go.bison9.com/agent/toolspec"
)

// endpointConfigJSON is a configuration with one endpoint whose only
// parameter is param (a JSON object).
func endpointConfigJSON(param string) string {
	return `{"services": {"test": {"name": "Test", "baseURL": "https://api.example.com",
		"auth": {"type": "none"},
		"endpoints": [{"id": "list", "name": "List", "description": "list", "method": "GET", "path": "/list", "response": {"type": "text"},
			"parameters": [` + param + `]}]}}}`
}

// commandConfigJSON is a configuration with one command whose parameters are
// executable and param (a JSON object).
func commandConfigJSON(param string) string {
	return `{"commands": {"tools": {"name": "Tools", "commands": [{"id": "run", "name": "Run", "description": "run",
		"parameters": [
			{"name": "executable", "type": "string", "location": "control", "default": "/bin/true", "static": true},
			` + param + `]}]}}}`
}

// warningLines returns each warning as its String.
func warningLines(warnings []ConfigWarning) []string {
	var lines []string
	for _, w := range warnings {
		lines = append(lines, w.String())
	}
	return lines
}

func TestConfigWarnsOnValidationRulesOutsideValidation(t *testing.T) {
	const where = "test.json: service test, tool test_list, parameter "
	tests := []struct {
		name string
		json string
		want []string
	}{
		{name: "enum under validation", json: endpointConfigJSON(
			`{"name": "order", "type": "string", "location": "query", "validation": {"enum": ["asc", "desc"]}}`)},
		{name: "enum beside validation", json: endpointConfigJSON(
			`{"name": "order", "type": "string", "location": "query", "enum": ["asc", "desc"]}`),
			want: []string{where + `order: "enum" is ignored outside "validation"; move it under "validation" to enforce it, or delete it`}},
		{name: "enum beside validation with a default outside it", json: endpointConfigJSON(
			`{"name": "order", "type": "string", "location": "query", "default": "name", "enum": ["asc", "desc"]}`),
			want: []string{where + `order: "enum" is ignored outside "validation"; move it under "validation" to enforce it, or delete it`}},
		{name: "uncompilable pattern beside validation", json: endpointConfigJSON(
			`{"name": "code", "type": "string", "location": "query", "pattern": "^[A-Z"}`),
			want: []string{where + `code: "pattern" is ignored outside "validation"; move it under "validation" to enforce it, or delete it`}},
		{name: "several rules beside validation", json: endpointConfigJSON(
			`{"name": "size", "type": "number", "location": "query", "minimum": 1, "maximum": 9, "maxLength": 2, "minLength": 5, "format": "x"}`),
			want: []string{where + `size: "format", "maxLength", "maximum", "minLength", "minimum" are ignored outside "validation"; move them under "validation" to enforce them, or delete them`}},
		{name: "command parameter", json: commandConfigJSON(
			`{"name": "TZ", "type": "string", "location": "environment", "pattern": "^[A-Za-z_/]+$"}`),
			want: []string{`test.json: command group tools, tool tools_run, parameter TZ: "pattern" is ignored outside "validation"; move it under "validation" to enforce it, or delete it`}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := LoadConfigFromJSON([]byte(tt.json), "test.json")
			require.NoError(t, err)
			assert.Equal(t, tt.want, warningLines(cfg.Warnings))
		})
	}
}

func TestConfigWarningFields(t *testing.T) {
	cfg, err := LoadConfigFromJSON([]byte(commandConfigJSON(
		`{"name": "TZ", "type": "string", "location": "environment", "pattern": "x", "maxLength": 3}`)), "c.json")
	require.NoError(t, err)
	require.Len(t, cfg.Warnings, 1)
	w := cfg.Warnings[0]
	assert.Equal(t, "c.json", w.File)
	assert.Equal(t, "", w.Service)
	assert.Equal(t, "tools", w.CommandGroup)
	assert.Equal(t, "tools_run", w.Tool)
	assert.Equal(t, "TZ", w.Parameter)
	assert.Equal(t, []string{"maxLength", "pattern"}, w.Keys)
	assert.Equal(t, `"maxLength", "pattern" are ignored outside "validation"; move them under "validation" to enforce them, or delete them`, w.Message)
}

// warnLogger records the warnings logged through it.
type warnLogger struct {
	*testlogger.Logger
	warnings []string
}

func (l *warnLogger) Warning(msg string) { l.warnings = append(l.warnings, msg) }
func (l *warnLogger) Warningf(format string, v ...any) {
	l.warnings = append(l.warnings, fmt.Sprintf(format, v...))
}

// misplacedEnumJSON is a configuration with an endpoint whose "style"
// parameter has its enum beside "validation", as the shipped trello.json and
// microsoft365.json had up to 0.4.20.
func misplacedEnumJSON(baseURL string) string {
	return `{"services": {"test": {"name": "Test", "baseURL": "` + baseURL + `", "auth": {"type": "none"},
		"endpoints": [{"id": "echo", "name": "Echo", "description": "echo", "method": "GET", "path": "/echo",
			"response": {"type": "text"},
			"parameters": [{"name": "style", "description": "style", "type": "string", "required": false,
				"location": "query", "default": "plain", "enum": ["plain", "loud"]}]}]}}}`
}

func TestMisplacedValidationIsIgnoredAndReported(t *testing.T) {
	var gotQuery atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery.Store(r.URL.RawQuery)
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	path := filepath.Join(t.TempDir(), "legacy.json")
	require.NoError(t, os.WriteFile(path, []byte(misplacedEnumJSON(srv.URL)), 0o600))
	want := []string{path + `: service test, tool test_echo, parameter style: "enum" is ignored outside "validation"; move it under "validation" to enforce it, or delete it`}

	logger := &warnLogger{Logger: testlogger.New(t)}
	f, err := New(WithLogger(logger), WithJSONConfig(path))
	require.NoError(t, err)
	require.NotNil(t, f.config, "the file must load")
	assert.Equal(t, want, warningLines(f.ConfigWarnings()))
	assert.Equal(t, []string{"Configuration " + path + " loaded with 1 warning(s)", want[0]}, logger.warnings)

	// The misplaced enum is not enforced, and is not in the tool's schema.
	def := findToolSpec(f.ToolSpecDefinitions("tenant"), "test_echo")
	require.NotNil(t, def)
	for _, p := range def.Parameters {
		assert.Empty(t, p.Enum)
	}
	res, err := def.Handler(&toolspec.ToolCall{Ctx: context.Background(), Args: map[string]any{"style": "weird"}})
	require.NoError(t, err)
	assert.False(t, res.IsError)
	assert.Equal(t, "style=weird", gotQuery.Load())

	// A directory load, the path that merges files, reports them too.
	dirFusion, err := New(WithConfigDir(filepath.Dir(path)))
	require.NoError(t, err)
	assert.Equal(t, want, warningLines(dirFusion.ConfigWarnings()))
}

func TestConfigWarnsOnDefaultOutsideEnum(t *testing.T) {
	tests := []struct {
		name string
		json string
		want []string
	}{
		{name: "endpoint default in its enum", json: endpointConfigJSON(
			`{"name": "order", "type": "string", "location": "query", "default": "asc", "validation": {"enum": ["asc", "desc"]}}`)},
		{name: "endpoint default outside its enum", json: endpointConfigJSON(
			`{"name": "order", "type": "string", "location": "query", "default": "name desc", "validation": {"enum": ["asc", "desc"]}}`),
			want: []string{`test.json: service test, tool test_list, parameter order: default "name desc" is not one of its enum values (asc, desc); ` +
				`it is still used when a call leaves the parameter out, but a call that passes it is refused. Add it to the enum or change the default`}},
		{name: "endpoint number default in its enum", json: endpointConfigJSON(
			`{"name": "level", "type": "number", "location": "query", "default": 2, "validation": {"enum": [1, 2]}}`)},
		{name: "endpoint number default outside its enum", json: endpointConfigJSON(
			`{"name": "level", "type": "number", "location": "query", "default": 3, "validation": {"enum": [1, 2]}}`),
			want: []string{`test.json: service test, tool test_list, parameter level: default "3" is not one of its enum values (1, 2); ` +
				`it is still used when a call leaves the parameter out, but a call that passes it is refused. Add it to the enum or change the default`}},
		{name: "endpoint enum without a default", json: endpointConfigJSON(
			`{"name": "order", "type": "string", "location": "query", "validation": {"enum": ["asc", "desc"]}}`)},
		{name: "command default in its enum", json: commandConfigJSON(
			`{"name": "style", "type": "string", "location": "environment", "default": "plain", "validation": {"enum": ["plain", "loud"]}}`)},
		{name: "command default outside its enum", json: commandConfigJSON(
			`{"name": "style", "type": "string", "location": "environment", "default": "weird", "validation": {"enum": ["plain", "loud"]}}`),
			want: []string{`test.json: command group tools, tool tools_run, parameter style: default "weird" is not one of its enum values (plain, loud); ` +
				`it is still used when a call leaves the parameter out, but a call that passes it is refused. Add it to the enum or change the default`}},
		{name: "static default is the configuration's own", json: commandConfigJSON(
			`{"name": "style", "type": "string", "location": "environment", "default": "weird", "static": true, "validation": {"enum": ["plain", "loud"]}}`)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := LoadConfigFromJSON([]byte(tt.json), "test.json")
			require.NoError(t, err)
			assert.Equal(t, tt.want, warningLines(cfg.Warnings))
		})
	}
}

func TestConfigRefusesInvalidCommandValidation(t *testing.T) {
	tests := []struct {
		name    string
		param   string
		wantErr string
	}{
		{"pattern that does not compile", `{"name": "code", "type": "string", "location": "environment", "validation": {"pattern": "^[A-Z"}}`,
			"command tools_run: parameter code: invalid regex pattern"},
		{"minLength above maxLength", `{"name": "code", "type": "string", "location": "environment", "validation": {"minLength": 5, "maxLength": 2}}`,
			"command tools_run: parameter code: minLength cannot be greater than maxLength"},
		{"negative minLength", `{"name": "code", "type": "string", "location": "environment", "validation": {"minLength": -1}}`,
			"command tools_run: parameter code: minLength cannot be negative"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := LoadConfigFromJSON([]byte(commandConfigJSON(tt.param)), "test.json")
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

// TestShippedConfigsLoad loads every shipped configuration, so a rule the
// loader enforces is never broken by a configuration we ship.
func TestShippedConfigsLoad(t *testing.T) {
	paths, err := filepath.Glob("../configs/*.json")
	require.NoError(t, err)
	examples, err := filepath.Glob("../configs/examples/*.json")
	require.NoError(t, err)
	paths = append(paths, examples...)
	require.NotEmpty(t, paths)

	for _, path := range paths {
		if strings.HasSuffix(path, "schema.json") {
			continue
		}
		t.Run(filepath.Base(path), func(t *testing.T) {
			cfg, err := LoadConfigFromFile(path)
			require.NoError(t, err)
			assert.Empty(t, cfg.Warnings)
		})
	}
}

// TestPreviouslyShippedConfigsLoad loads every configuration shipped at the
// given releases, read from git, so a rule the loader enforces never removes
// a service an existing install has. It needs the repository's tags.
func TestPreviouslyShippedConfigsLoad(t *testing.T) {
	for _, tag := range []string{"v0.4.19", "v0.4.20"} {
		out, err := exec.Command("git", "ls-tree", "--name-only", tag, "../configs/").Output()
		if err != nil {
			t.Skipf("git tag %s not available: %v", tag, err)
		}
		for _, name := range strings.Fields(string(out)) {
			if !strings.HasSuffix(name, ".json") || strings.HasSuffix(name, "schema.json") {
				continue
			}
			t.Run(tag+"/"+filepath.Base(name), func(t *testing.T) {
				data, err := exec.Command("git", "show", tag+":"+name).Output()
				require.NoError(t, err)
				_, err = LoadConfigFromJSON(data, name)
				require.NoError(t, err)
			})
		}
	}
}
