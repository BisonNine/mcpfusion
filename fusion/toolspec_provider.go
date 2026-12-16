/******************************************************************************
 * Copyright (c) 2025-2026 Tenebris Technologies Inc.                         *
 * Please see LICENSE file for details.                                       *
 ******************************************************************************/

package fusion

import (
	"context"
	"time"

	"go.bison9.com/agent/toolspec"
	"go.bison9.com/mcpfusion/global"
)

// commandToolServiceName is the ServiceName set in the TenantContext of a
// command tool call. Command tools are not services; this keeps the value they
// carried when they were named command_<id>.
const commandToolServiceName = "command"

// ToolSpecDefinitions converts every tool RegisterTools produces (endpoint tools,
// <service>_auth_setup tools, and <group>_<id> command tools) into transport-neutral
// toolspec.ToolDefinition values for a host application.
//
// tenant is the caller's tenant hash: the underlying fusion handlers require a
// *TenantContext in the call context even for auth:none endpoints (handler.go
// rejects a missing tenant), so each generated handler injects one keyed to this
// tenant. Namespacing is the aggregator's job (toolspec names are BARE), so tool
// names are passed through unchanged — they already carry the service prefix
// fusion assigned (e.g. "google_calendar_events_list").
//
// Security note: command tools execute local processes on the host; an
// embedded host must gate exposure of these accordingly.
func (f *Fusion) ToolSpecDefinitions(tenant string) []toolspec.ToolDefinition {
	tools := f.buildTools()
	out := make([]toolspec.ToolDefinition, 0, len(tools))

	for i := range tools {
		td := tools[i].def
		group := tools[i].owner
		// Command tools are not services: their TenantContext carries the
		// fixed commandToolServiceName (command handlers do not consult it),
		// and they never take a service's RevealTogether.
		service := commandToolServiceName
		revealTogether := false
		if tools[i].isService {
			service = group
			if svc := f.Service(service); svc != nil {
				revealTogether = svc.RevealTogether
			}
		}
		params := convertParameters(td.Parameters)
		var document *toolspec.DocumentOutput
		if td.Document != nil && td.DocumentHandler != nil {
			document = &toolspec.DocumentOutput{Deliver: td.Document.Deliver}
		}
		out = append(out, toolspec.ToolDefinition{
			Name:        td.Name,
			Description: td.Description,
			Parameters:  params,
			// Pre-derive the JSON Schema so RawSchema is populated verbatim, matching
			// the "use the already-built schema" contract embedded hosts expect.
			RawSchema: toolspec.ParametersToSchema(params),
			Hints:     convertHints(td.Hints),
			Handler:   f.wrapToolHandler(td.Handler, td.DocumentHandler, tenant, service),
			Document:  document,
			// Group + RevealTogether let a discovery-aware host unlock all of a
			// service's tools in one search. Group is the owning service key or
			// command group key; RevealTogether comes from the service's
			// reveal_together config.
			Group:          group,
			RevealTogether: revealTogether,
		})
	}
	return out
}

// convertParameters maps fusion/global parameters onto toolspec parameters,
// preserving type, constraints, and examples so the derived JSON Schema matches
// what the parameter declared.
func convertParameters(params []global.Parameter) []toolspec.Parameter {
	if len(params) == 0 {
		return nil
	}
	out := make([]toolspec.Parameter, 0, len(params))
	for _, p := range params {
		out = append(out, toolspec.Parameter{
			Name:        p.Name,
			Description: p.Description,
			Required:    p.Required,
			Type:        p.Type,
			Items:       p.Items,
			Default:     p.Default,
			Enum:        p.Enum,
			Pattern:     p.Pattern,
			Minimum:     p.Minimum,
			Maximum:     p.Maximum,
			MinLength:   p.MinLength,
			MaxLength:   p.MaxLength,
			Format:      p.Format,
			Examples:    p.Examples,
		})
	}
	return out
}

// wrapToolHandler adapts a global.ToolHandler to a toolspec.ToolHandler. It
// injects a *TenantContext (fusion requires one even for auth:none) and threads
// the call context to fusion's contextAwareHandler via the "__mcp_context" key it
// expects, then maps the (string, error) return onto a *toolspec.Result.
func (f *Fusion) wrapToolHandler(handler global.ToolHandler, documentHandler global.DocumentToolHandler, tenant, service string) toolspec.ToolHandler {
	return func(call *toolspec.ToolCall) (*toolspec.Result, error) {
		ctx := call.Ctx
		if ctx == nil {
			ctx = context.Background()
		}
		ctx = context.WithValue(ctx, global.TenantContextKey, &TenantContext{
			TenantHash:  tenant,
			ServiceName: service,
			CreatedAt:   time.Now(),
		})

		// Copy args and thread the context through the key the contextAwareHandler
		// (and auth_setup handler) look for, so a per-call ctx is honored without
		// changing fusion's legacy map-only handler signature.
		options := make(map[string]any, len(call.Args)+1)
		for k, v := range call.Args {
			options[k] = v
		}
		options["__mcp_context"] = ctx

		var (
			out       string
			documents []global.Document
			err       error
		)
		if documentHandler != nil {
			out, documents, err = documentHandler(options)
		} else {
			out, err = handler(options)
		}
		result := &toolspec.Result{ForLLM: out}
		for _, d := range documents {
			result.Documents = append(result.Documents,
				toolspec.Document{Name: d.Name, MIMEType: d.MIMEType, Data: d.Data})
		}
		if err != nil {
			result.IsError = true
			result.Err = err
		}
		return result, err
	}
}

// convertHints maps fusion/global tool hints onto toolspec tool hints.
func convertHints(h *global.ToolHints) *toolspec.ToolHints {
	if h == nil {
		return nil
	}
	return &toolspec.ToolHints{
		ReadOnly:    h.ReadOnly,
		Destructive: h.Destructive,
		Idempotent:  h.Idempotent,
		OpenWorld:   h.OpenWorld,
	}
}
