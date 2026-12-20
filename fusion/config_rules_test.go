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

func TestConfigRefusesValidationRulesOutsideValidation(t *testing.T) {
	tests := []struct {
		name    string
		json    string
		wantErr string // empty when the configuration must load
	}{
		{name: "enum under validation", json: endpointConfigJSON(
			`{"name": "order", "type": "string", "location": "query", "validation": {"enum": ["asc", "desc"]}}`)},
		{name: "enum beside validation", json: endpointConfigJSON(
			`{"name": "order", "type": "string", "location": "query", "enum": ["asc", "desc"]}`),
			wantErr: `parameter order: "enum" is not read there; put it inside "validation"`},
		{name: "pattern beside validation", json: endpointConfigJSON(
			`{"name": "code", "type": "string", "location": "query", "pattern": "^[A-Z]+$"}`),
			wantErr: `parameter code: "pattern" is not read there; put it inside "validation"`},
		{name: "several rules beside validation", json: endpointConfigJSON(
			`{"name": "size", "type": "number", "location": "query", "minimum": 1, "maximum": 9, "maxLength": 2}`),
			wantErr: `parameter size: "maxLength", "maximum", "minimum" are not read there; put them inside "validation"`},
		{name: "command parameter", json: commandConfigJSON(
			`{"name": "TZ", "type": "string", "location": "environment", "pattern": "^[A-Za-z_/]+$"}`),
			wantErr: `parameter TZ: "pattern" is not read there; put it inside "validation"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := LoadConfigFromJSON([]byte(tt.json), "test.json")
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestConfigRefusesDefaultOutsideEnum(t *testing.T) {
	tests := []struct {
		name    string
		json    string
		wantErr string // empty when the configuration must load
	}{
		{name: "endpoint default in its enum", json: endpointConfigJSON(
			`{"name": "order", "type": "string", "location": "query", "default": "asc", "validation": {"enum": ["asc", "desc"]}}`)},
		{name: "endpoint default outside its enum", json: endpointConfigJSON(
			`{"name": "order", "type": "string", "location": "query", "default": "name desc", "validation": {"enum": ["asc", "desc"]}}`),
			wantErr: "default: validation failed for parameter order: value must be one of: asc, desc (value: name desc)"},
		{name: "endpoint number default in its enum", json: endpointConfigJSON(
			`{"name": "level", "type": "number", "location": "query", "default": 2, "validation": {"enum": [1, 2]}}`)},
		{name: "endpoint number default outside its enum", json: endpointConfigJSON(
			`{"name": "level", "type": "number", "location": "query", "default": 3, "validation": {"enum": [1, 2]}}`),
			wantErr: "value must be one of: 1, 2 (value: 3)"},
		{name: "endpoint enum without a default", json: endpointConfigJSON(
			`{"name": "order", "type": "string", "location": "query", "validation": {"enum": ["asc", "desc"]}}`)},
		{name: "command default in its enum", json: commandConfigJSON(
			`{"name": "style", "type": "string", "location": "environment", "default": "plain", "validation": {"enum": ["plain", "loud"]}}`)},
		{name: "command default outside its enum", json: commandConfigJSON(
			`{"name": "style", "type": "string", "location": "environment", "default": "weird", "validation": {"enum": ["plain", "loud"]}}`),
			wantErr: "command tools_run: parameter style: default: validation failed for parameter style: value must be one of: plain, loud (value: weird)"},
		{name: "static command default outside its enum", json: commandConfigJSON(
			`{"name": "style", "type": "string", "location": "environment", "default": "weird", "static": true, "validation": {"enum": ["plain", "loud"]}}`),
			wantErr: "value must be one of: plain, loud (value: weird)"},
		{name: "command pattern that does not compile", json: commandConfigJSON(
			`{"name": "code", "type": "string", "location": "environment", "validation": {"pattern": "^[A-Z"}}`),
			wantErr: "command tools_run: parameter code: invalid regex pattern"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := LoadConfigFromJSON([]byte(tt.json), "test.json")
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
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
			_, err := LoadConfigFromFile(path)
			require.NoError(t, err)
		})
	}
}
