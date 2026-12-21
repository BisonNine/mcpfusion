/******************************************************************************
 * Copyright (c) 2025-2026 Tenebris Technologies Inc.                         *
 * Please see LICENSE file for details.                                       *
 ******************************************************************************/

package fusion

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tenebris-tech/mlogger/testlogger"
	"go.bison9.com/mcpfusion/global"
)

// newTestLogger returns a Logger backed by t for use across fusion package tests.
func newTestLogger(t *testing.T) *testlogger.Logger {
	t.Helper()
	return testlogger.New(t)
}

// TestJSONConfigFileCommand loads a command tool from a JSON file and runs
// it, with a flag argument, a prefixed argument and stdin.
func TestJSONConfigFileCommand(t *testing.T) {
	const config = `{
  "commands": {
    "text": {
      "name": "Text tools",
      "commands": [{
        "id": "search",
        "name": "Search",
        "description": "Search text",
        "parameters": [
          {"name": "-i", "type": "boolean", "location": "argument"},
          {"name": "phrase", "type": "string", "required": true, "location": "argument", "prefix": "-e"},
          {"name": "text", "type": "string", "required": true, "location": "stdin"},
          {"name": "executable", "type": "string", "location": "control", "default": "/usr/bin/grep", "static": true}
        ]
      }]
    }
  }
}`
	path := filepath.Join(t.TempDir(), "text.json")
	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	fusion, err := New(WithLogger(newTestLogger(t)), WithJSONConfig(path))
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	var tool *global.ToolDefinition
	tools := fusion.RegisterTools()
	for i := range tools {
		if tools[i].Name == "text_search" {
			tool = &tools[i]
			break
		}
	}
	if tool == nil {
		t.Fatal("text_search tool not found")
	}

	result, err := tool.Handler(map[string]any{
		"-i":     true,
		"phrase": "hello",
		"text":   "Hello there\nbye\n",
	})
	if err != nil {
		t.Fatalf("Execution failed: %v", err)
	}
	if !strings.Contains(result, "Exit Code: 0") || !strings.Contains(result, "Hello there") {
		t.Errorf("result = %q, want exit code 0 and the matching line", result)
	}
	if strings.Contains(result, "bye") {
		t.Errorf("result = %q, want only the matching line", result)
	}
}
