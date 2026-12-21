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
)

func float(v float64) *float64 { return &v }

func TestValueFormats(t *testing.T) {
	tests := map[string]struct {
		valid   []string
		invalid []string
	}{
		"date": {
			valid:   []string{"2026-01-31", "2024-02-29"},
			invalid: []string{"2026-1-31", "2026-02-30", "20260131", "2026-01-31T00:00:00Z", "31/01/2026"},
		},
		"date-time": {
			valid:   []string{"2026-01-31T14:30:00Z", "2026-01-31T14:30:00.123-05:00"},
			invalid: []string{"2026-01-31", "2026-01-31T14:30:00", "2026-01-31 14:30:00Z", "yesterday"},
		},
		"time": {
			valid:   []string{"14:30:00Z", "14:30:00.5+01:00"},
			invalid: []string{"14:30", "14:30:00", "2pm"},
		},
		"email": {
			valid:   []string{"alice@example.com", "bob.smith+tag@mail.example.org"},
			invalid: []string{"Alice <alice@example.com>", "alice", "alice@", "alice@example.com, bob@example.com"},
		},
		"uri": {
			valid:   []string{"https://example.com/path?q=1", "ftp://files.example.com"},
			invalid: []string{"/relative/path", "example.com", "mailto:alice@example.com", "https://"},
		},
		"url": {
			valid:   []string{"http://example.com"},
			invalid: []string{"example.com/page"},
		},
		"uuid": {
			valid:   []string{"123e4567-e89b-12d3-a456-426614174000", "123E4567-E89B-12D3-A456-426614174000"},
			invalid: []string{"123e4567e89b12d3a456426614174000", "123e4567-e89b-12d3-a456-42661417400", "{123e4567-e89b-12d3-a456-426614174000}"},
		},
		"ipv4": {
			valid:   []string{"192.0.2.1", "10.0.0.255"},
			invalid: []string{"256.0.0.1", "192.0.2", "01.2.3.4", "2001:db8::1"},
		},
		"ipv6": {
			valid:   []string{"2001:db8::1", "::1", "::ffff:192.0.2.1"},
			invalid: []string{"192.0.2.1", "2001:db8::g", "fe80::1%eth0"},
		},
		"hostname": {
			valid:   []string{"example.com", "a-b.example", "localhost"},
			invalid: []string{"-a.example", "a_b.example", "example.com.", "a..b", ""},
		},
	}
	require.Len(t, tests, len(valueFormats), "every enforced format is tested")
	for name, tt := range tests {
		format, known := valueFormats[name]
		require.True(t, known, name)
		for _, s := range tt.valid {
			assert.True(t, format.valid(s), "%s should accept %q", name, s)
		}
		for _, s := range tt.invalid {
			assert.False(t, format.valid(s), "%s should refuse %q", name, s)
		}
	}
}

// rangeTestCommand writes "$count|$ratio|$mail" to marker.
func rangeTestCommand(marker string) CommandConfig {
	return CommandConfig{
		ID: "check", Name: "check", Description: "write the arguments",
		Parameters: []ParameterConfig{
			{Name: "executable", Type: ParameterTypeString, Location: ParameterLocationControl, Default: "/bin/sh", Static: true},
			{Name: "flag", Type: ParameterTypeString, Location: ParameterLocationArgument, Default: "-c", Static: true},
			{Name: "script", Type: ParameterTypeString, Location: ParameterLocationArgument, Static: true,
				Default: `printf '%s|%s|%s' "$count" "$ratio" "$mail" > "$MARKER"`},
			{Name: "MARKER", Type: ParameterTypeString, Location: ParameterLocationEnvironment, Static: true, Default: marker},
			{Name: "count", Type: ParameterTypeInteger, Location: ParameterLocationEnvironment,
				Validation: &ValidationConfig{Minimum: float(1), Maximum: float(10)}},
			{Name: "ratio", Type: ParameterTypeNumber, Location: ParameterLocationEnvironment,
				Validation: &ValidationConfig{Minimum: float(0.5)}},
			{Name: "mail", Type: ParameterTypeString, Location: ParameterLocationEnvironment,
				Validation: &ValidationConfig{Format: "email"}},
		},
	}
}

func TestCommandRangeAndFormat(t *testing.T) {
	tests := []struct {
		name    string
		args    map[string]any
		want    string
		wantErr string
	}{
		{name: "inside the range", args: map[string]any{"count": float64(5), "ratio": 0.75}, want: "5|0.75|"},
		{name: "bounds are inclusive", args: map[string]any{"count": float64(10), "ratio": 0.5}, want: "10|0.5|"},
		{name: "below the minimum", args: map[string]any{"count": float64(0)},
			wantErr: "validation failed for parameter count: must be at least 1 (value: 0)"},
		{name: "above the maximum", args: map[string]any{"count": float64(11)},
			wantErr: "validation failed for parameter count: must be at most 10 (value: 11)"},
		{name: "fractional minimum", args: map[string]any{"ratio": 0.25},
			wantErr: "validation failed for parameter ratio: must be at least 0.5 (value: 0.25)"},
		{name: "a numeric string is checked as a number", args: map[string]any{"count": "12"},
			wantErr: "validation failed for parameter count: must be at most 10 (value: 12)"},
		{name: "a non-numeric value is passed as before", args: map[string]any{"count": "many"}, want: "many||"},
		{name: "valid email", args: map[string]any{"mail": "alice@example.com"}, want: "||alice@example.com"},
		{name: "invalid email", args: map[string]any{"mail": "Alice <alice@example.com>"},
			wantErr: "validation failed for parameter mail: value must be an email address without a display name, " +
				"such as alice@example.com (value: Alice <alice@example.com>)"},
		{name: "absent values are not checked", args: map[string]any{}, want: "||"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			marker := filepath.Join(t.TempDir(), "ran")
			f := newDocumentTestFusion(t, rangeTestCommand(marker))
			def := findToolSpec(f.ToolSpecDefinitions("tenant"), "reports_check")
			require.NotNil(t, def)
			_, err := def.Handler(&toolspec.ToolCall{Ctx: context.Background(), Args: tt.args})
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Equal(t, tt.wantErr, err.Error())
				var verr *ValidationError
				assert.ErrorAs(t, err, &verr)
				_, statErr := os.Stat(marker)
				assert.True(t, os.IsNotExist(statErr), "the command must not run")
				return
			}
			require.NoError(t, err)
			got, readErr := os.ReadFile(marker)
			require.NoError(t, readErr)
			assert.Equal(t, tt.want, string(got))
		})
	}
}

func TestEndpointRangeAndFormat(t *testing.T) {
	tests := []struct {
		name      string
		args      map[string]any
		wantQuery string
		wantErr   string
	}{
		{name: "inside the range", args: map[string]any{"top": float64(1000)}, wantQuery: "top=1000"},
		{name: "above the maximum", args: map[string]any{"top": float64(1001)},
			wantErr: "validation failed for parameter top: must be at most 1000 (value: 1001)"},
		{name: "below the minimum", args: map[string]any{"top": float64(0)},
			wantErr: "validation failed for parameter top: must be at least 1 (value: 0)"},
		{name: "a numeric string is checked as a number", args: map[string]any{"top": "2000"},
			wantErr: "validation failed for parameter top: must be at most 1000 (value: 2000)"},
		{name: "a non-numeric value is refused as before", args: map[string]any{"top": "many"},
			wantErr: "validation failed for parameter top: expected number type (value: many)"},
		{name: "valid date", args: map[string]any{"day": "2026-01-31"}, wantQuery: "day=2026-01-31"},
		{name: "invalid date", args: map[string]any{"day": "31/01/2026"},
			wantErr: "validation failed for parameter day: value must be an RFC 3339 date (YYYY-MM-DD), such as 2026-01-31 (value: 31/01/2026)"},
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

			f, err := New(WithConfig(&Config{Services: map[string]*ServiceConfig{"test": {
				Name: "Test", BaseURL: srv.URL, Auth: AuthConfig{Type: AuthTypeNone},
				Endpoints: []EndpointConfig{{
					ID: "list", Name: "List", Description: "list", Method: "GET", Path: "/list",
					Response: ResponseConfig{Type: ResponseTypeText},
					Parameters: []ParameterConfig{
						{Name: "top", Type: ParameterTypeNumber, Location: ParameterLocationQuery,
							Validation: &ValidationConfig{Minimum: float(1), Maximum: float(1000)}},
						{Name: "day", Type: ParameterTypeString, Location: ParameterLocationQuery,
							Validation: &ValidationConfig{Format: "date"}},
					},
				}},
			}}}))
			require.NoError(t, err)
			def := findToolSpec(f.ToolSpecDefinitions("tenant"), "test_list")
			require.NotNil(t, def)
			res, err := def.Handler(&toolspec.ToolCall{Ctx: context.Background(), Args: tt.args})
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Equal(t, tt.wantErr, err.Error())
				assert.True(t, res.IsError)
				assert.Zero(t, requests.Load(), "no request may be sent")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantQuery, gotQuery.Load())
		})
	}
}

func TestSchemaCarriesRangeAndFormat(t *testing.T) {
	f := newDocumentTestFusion(t, rangeTestCommand("/dev/null"))
	def := findToolSpec(f.ToolSpecDefinitions("tenant"), "reports_check")
	require.NotNil(t, def)
	props := def.RawSchema["properties"].(map[string]any)
	count := props["count"].(map[string]any)
	assert.EqualValues(t, 1, count["minimum"])
	assert.EqualValues(t, 10, count["maximum"])
	assert.Equal(t, "email", props["mail"].(map[string]any)["format"])
}

func TestConfigRangeAndFormatRules(t *testing.T) {
	const where = "test.json: service test, tool test_list, parameter "
	tests := []struct {
		name    string
		param   string
		want    []string // warnings
		wantErr string
	}{
		{name: "valid range", param: `{"name": "top", "type": "number", "location": "query", "default": 10, "validation": {"minimum": 1, "maximum": 1000}}`},
		{name: "minimum above maximum", param: `{"name": "top", "type": "number", "location": "query", "validation": {"minimum": 10, "maximum": 1}}`,
			wantErr: "minimum cannot be greater than maximum"},
		{name: "range on a string", param: `{"name": "top", "type": "string", "location": "query", "validation": {"minimum": 1}}`,
			want: []string{where + `top: "minimum" applies only to number and integer parameters; it is not enforced`}},
		{name: "default outside the range", param: `{"name": "top", "type": "number", "location": "query", "default": 2000, "validation": {"maximum": 1000}}`,
			want: []string{where + `top: default 2000 is outside its range (at most 1000); it is still used when a call ` +
				`leaves the parameter out, but a call that passes it is refused. Change the default or the range`}},
		{name: "known format", param: `{"name": "day", "type": "string", "location": "query", "validation": {"format": "date"}}`},
		{name: "unknown format", param: `{"name": "day", "type": "string", "location": "query", "validation": {"format": "int32"}}`,
			want: []string{where + `day: unknown format "int32" is not enforced`}},
		{name: "format on a number", param: `{"name": "day", "type": "number", "location": "query", "validation": {"format": "date"}}`,
			want: []string{where + `day: "format" applies only to string parameters; it is not enforced`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := LoadConfigFromJSON([]byte(endpointConfigJSON(tt.param)), "test.json")
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, warningLines(cfg.Warnings))
		})
	}
}
