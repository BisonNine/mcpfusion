/******************************************************************************
 * Copyright (c) 2025-2026 Tenebris Technologies Inc.                         *
 * Please see LICENSE file for details.                                       *
 ******************************************************************************/

package mcpserver

import (
	"testing"

	"github.com/tenebris-tech/mlogger"
	"go.bison9.com/mcpfusion/global"
)

type schemaTestProvider struct{}

func (schemaTestProvider) RegisterTools() []global.ToolDefinition {
	minimum, maximum := 1.0, 1000.0
	return []global.ToolDefinition{{
		Name:        "probe",
		Description: "probe",
		Parameters: []global.Parameter{
			{Name: "top", Type: "number", Minimum: &minimum, Maximum: &maximum},
			{Name: "mail", Type: "string", Format: "email"},
		},
		Handler: func(map[string]any) (string, error) { return "", nil },
	}}
}

func TestToolSchemaCarriesRangeAndFormat(t *testing.T) {
	s, err := New(WithLogger(mlogger.NewMemoryLogger()), WithListen("127.0.0.1:0"),
		WithToolProviders([]global.ToolProvider{schemaTestProvider{}}))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	tool := s.Server().GetTool("probe")
	if tool == nil {
		t.Fatal("tool probe not registered")
	}
	props := tool.Tool.InputSchema.Properties
	top := props["top"].(map[string]any)
	if top["minimum"] != 1.0 || top["maximum"] != 1000.0 {
		t.Errorf("top schema = %v, want minimum 1 and maximum 1000", top)
	}
	if mail := props["mail"].(map[string]any); mail["format"] != "email" {
		t.Errorf("mail schema = %v, want format email", mail)
	}
}
