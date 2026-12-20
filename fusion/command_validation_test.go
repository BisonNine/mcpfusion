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

// validationTestCommand is a shell command that writes
// "$code|$note|$day|$fixed" to marker, so a test can tell whether it ran and
// what it received.
func validationTestCommand(marker string) CommandConfig {
	minNote, maxNote := 2, 5
	return CommandConfig{
		ID:          "check",
		Name:        "check",
		Description: "write the arguments",
		Parameters: []ParameterConfig{
			{Name: "executable", Type: ParameterTypeString, Location: ParameterLocationControl, Default: "/bin/sh", Static: true},
			{Name: "flag", Type: ParameterTypeString, Location: ParameterLocationArgument, Default: "-c", Static: true},
			{Name: "script", Type: ParameterTypeString, Location: ParameterLocationArgument, Static: true,
				Default: `printf '%s|%s|%s|%s' "$code" "$note" "$day" "$fixed" > "$MARKER"`},
			{Name: "MARKER", Type: ParameterTypeString, Location: ParameterLocationEnvironment, Static: true, Default: marker},
			{Name: "code", Type: ParameterTypeString, Location: ParameterLocationEnvironment,
				Validation: &ValidationConfig{Pattern: `^[A-Z]{4}$`}},
			{Name: "note", Type: ParameterTypeString, Location: ParameterLocationEnvironment,
				Validation: &ValidationConfig{MinLength: &minNote, MaxLength: &maxNote}},
			{Name: "day", Type: ParameterTypeString, Location: ParameterLocationEnvironment,
				Validation: &ValidationConfig{Pattern: `^\d{8}$`}},
			// A static value is the configuration's own; it is not checked.
			{Name: "fixed", Type: ParameterTypeString, Location: ParameterLocationEnvironment, Static: true,
				Default: "lower", Validation: &ValidationConfig{Pattern: `^[A-Z]+$`}},
		},
	}
}

func TestCommandValidationRules(t *testing.T) {
	tests := []struct {
		name    string
		args    map[string]any
		want    string // marker contents when the command runs
		wantErr string // refusal text when it must not run
	}{
		{name: "values that pass every rule", args: map[string]any{"code": "CYYZ", "note": "hello", "day": "20260102"},
			want: "CYYZ|hello|20260102|lower"},
		{name: "absent values are not checked", args: map[string]any{}, want: "|||lower"},
		{name: "empty string counts as absent", args: map[string]any{"code": ""}, want: "|||lower"},
		{name: "pattern mismatch is refused", args: map[string]any{"code": "cyyz"},
			wantErr: "validation failed for parameter code: value does not match pattern: ^[A-Z]{4}$ (value: cyyz)"},
		{name: "too short is refused", args: map[string]any{"note": "a"},
			wantErr: "validation failed for parameter note: value length 1 is less than minimum 2 (value: a)"},
		{name: "too long is refused", args: map[string]any{"note": "abcdef"},
			wantErr: "validation failed for parameter note: value length 6 exceeds maximum 5 (value: abcdef)"},
		{name: "an ISO date is converted as for endpoint tools", args: map[string]any{"day": "2026-01-02"},
			want: "||20260102|lower"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			marker := filepath.Join(t.TempDir(), "ran")
			f := newDocumentTestFusion(t, validationTestCommand(marker))
			def := findToolSpec(f.ToolSpecDefinitions("tenant"), "reports_check")
			require.NotNil(t, def)

			res, err := def.Handler(&toolspec.ToolCall{Ctx: context.Background(), Args: tt.args})

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Equal(t, tt.wantErr, err.Error())
				assert.True(t, res.IsError)
				var verr *ValidationError
				assert.ErrorAs(t, err, &verr)
				_, statErr := os.Stat(marker)
				assert.True(t, os.IsNotExist(statErr), "the command must not run")
				return
			}
			require.NoError(t, err)
			got, readErr := os.ReadFile(marker)
			require.NoError(t, readErr, "the command must run")
			assert.Equal(t, tt.want, string(got))
		})
	}
}
