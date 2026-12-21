/******************************************************************************
 * Copyright (c) 2025-2026 Tenebris Technologies Inc.                         *
 * Please see LICENSE file for details.                                       *
 ******************************************************************************/

package config

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tenebris-tech/mlogger/testlogger"
)

// warnLogger records the warnings logged through it.
type warnLogger struct {
	*testlogger.Logger
	warnings []string
}

func (l *warnLogger) Warning(msg string) { l.warnings = append(l.warnings, msg) }
func (l *warnLogger) Warningf(format string, v ...any) {
	l.warnings = append(l.warnings, fmt.Sprintf(format, v...))
}

func TestManagerReportsConfigWarnings(t *testing.T) {
	dir := t.TempDir()
	legacy := filepath.Join(dir, "legacy.json")
	require.NoError(t, os.WriteFile(legacy, []byte(`{"commands": {"clock": {"name": "Clock", "commands": [
		{"id": "date", "name": "Date", "description": "date", "parameters": [
			{"name": "executable", "type": "string", "location": "control", "default": "/bin/date", "static": true},
			{"name": "TZ", "type": "string", "location": "environment", "pattern": "^[A-Za-z_/]+$"}]}]}}}`), 0o600))
	clean := filepath.Join(dir, "clean.json")
	require.NoError(t, os.WriteFile(clean, []byte(`{"commands": {"echo": {"name": "Echo", "commands": [
		{"id": "run", "name": "Run", "description": "run", "parameters": [
			{"name": "executable", "type": "string", "location": "control", "default": "/bin/echo", "static": true}]}]}}}`), 0o600))

	logger := &warnLogger{Logger: testlogger.New(t)}
	m := New(WithLogger(logger), WithConfigFiles(legacy, clean))
	require.NoError(t, m.LoadConfigs())
	assert.True(t, m.HasCommand("clock"), "the file with a misplaced key must still load")

	want := legacy + `: command group clock, tool clock_date, parameter TZ: "pattern" is ignored outside "validation"; ` +
		`move it under "validation" to enforce it, or delete it`
	warnings := m.ConfigWarnings()
	require.Len(t, warnings, 1)
	assert.Equal(t, want, warnings[0].String())
	assert.Equal(t, warnings, m.Config().Warnings)
	assert.Equal(t, []string{"Configuration " + legacy + " loaded with 1 warning(s)", want}, logger.warnings)

	// Loading again replaces the warnings rather than adding to them.
	require.NoError(t, m.LoadConfigs())
	assert.Len(t, m.ConfigWarnings(), 1)
}
