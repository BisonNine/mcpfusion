/******************************************************************************
 * Copyright (c) 2025-2026 Tenebris Technologies Inc.                         *
 * Please see LICENSE file for details.                                       *
 ******************************************************************************/

package fusion

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"go.bison9.com/mcpfusion/global"
)

// CommandHandler handles command execution for a specific command configuration
type CommandHandler struct {
	commandGroup *CommandGroupConfig
	command      *CommandConfig
	fusion       *Fusion
	executor     *CommandExecutor
}

// NewCommandHandler creates a new command handler
func NewCommandHandler(fusion *Fusion, commandGroup *CommandGroupConfig, command *CommandConfig) *CommandHandler {
	return &CommandHandler{
		commandGroup: commandGroup,
		command:      command,
		fusion:       fusion,
		executor:     NewCommandExecutor(WithLogger(fusion.logger)),
	}
}

// Handle executes the command with provided arguments
func (h *CommandHandler) Handle(ctx context.Context, args map[string]any) (string, error) {
	text, _, err := h.HandleDocument(ctx, args)
	return text, err
}

// HandleDocument executes the command like Handle and also returns its
// standard output as a document when the command has a document block and
// succeeded with output. The text is the same either way.
func (h *CommandHandler) HandleDocument(ctx context.Context, args map[string]any) (string, []global.Document, error) {
	// Refuse an argument the tool does not define, or a value its
	// parameter's validation rules reject, before anything runs.
	err := h.checkArgumentNames(args)
	if err == nil {
		err = h.checkValidation(args)
	}
	if err != nil {
		if h.fusion.logger != nil {
			h.fusion.logger.Errorf("Command %s_%s refused: %v", h.commandGroup.Name, h.command.ID, err)
		}
		return "", nil, err
	}

	// Extract control parameters
	execConfig := h.buildExecutionConfig(args)

	// Log execution
	if h.fusion.logger != nil {
		h.fusion.logger.Infof("Executing command %s_%s: %s %v",
			h.commandGroup.Name, h.command.ID, execConfig.Executable, execConfig.Args)
	}

	// Execute command
	result := h.executor.Execute(ctx, execConfig)

	// Log execution result
	if h.fusion.logger != nil {
		status := "success"
		if result.TimedOut {
			status = "timeout"
		} else if result.ExitCode != 0 && !result.AcceptedExitCode {
			status = "failed"
		}
		h.fusion.logger.Infof("Command %s_%s completed: status=%s exit_code=%d duration=%.2fs",
			h.commandGroup.Name, h.command.ID, status, result.ExitCode, result.Duration.Seconds())
	}

	// A command that did not exit 0 is an error result, as a failed API call
	// is; the error's text carries the exit code and the output.
	if err := h.executor.failure(result, execConfig.Timeout); err != nil {
		return "", nil, err
	}

	// A command that wrote nothing has no document to deliver.
	var documents []global.Document
	if h.command.Document != nil && result.Stdout != "" {
		documents = []global.Document{h.command.documentFor(args, result.Stdout)}
	}

	// Format and return response
	return h.executor.FormatResponse(result), documents, nil
}

// runtimeContextKey is the key under which the MCP server passes the call's
// context to a handler. It travels with the arguments but is not one.
const runtimeContextKey = "__mcp_context"

// checkArgumentNames refuses a call carrying an argument that is not one of
// the tool's public parameters. A static parameter is not public: its value
// comes from the configuration alone, so a caller naming one is refused like
// any other unknown argument. A nil or empty-string value counts as absent,
// as it does for every parameter, so it is not refused.
func (h *CommandHandler) checkArgumentNames(args map[string]any) error {
	var accepted []string
	public := make(map[string]bool, len(h.command.Parameters))
	for _, param := range h.command.Parameters {
		if !param.Static {
			public[param.Name] = true
			accepted = append(accepted, param.Name)
		}
	}

	var unknown []string
	for name := range args {
		if name == runtimeContextKey || public[name] {
			continue
		}
		if _, given := lookupArg(args, name); given {
			unknown = append(unknown, name)
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	sort.Strings(unknown)

	takes := "it takes no arguments"
	if len(accepted) > 0 {
		takes = "accepted: " + strings.Join(accepted, ", ")
	}
	if len(unknown) == 1 {
		return fmt.Errorf("validation failed for argument %s: not a parameter of this tool (%s)", unknown[0], takes)
	}
	return fmt.Errorf("validation failed for arguments %s: not parameters of this tool (%s)",
		strings.Join(unknown, ", "), takes)
}

// checkValidation refuses a call missing a required argument and applies each
// supplied argument's validation rules (pattern, length and enum), with the
// validator endpoint tools use. The enum is compared as the string the
// command would receive. An absent optional argument is not checked; its
// default, if any, is used as configured. A static parameter
// is not checked: the caller's value for it is never used. Like the endpoint
// validator, it may rewrite an argument in args (an ISO date given for a
// YYYYMMDD pattern).
func (h *CommandHandler) checkValidation(args map[string]any) error {
	validator := NewValidator(WithLogger(h.fusion.logger))
	for _, param := range h.command.Parameters {
		if param.Static {
			continue
		}
		value, exists := lookupArg(args, param.Name)
		if !exists {
			if param.Required {
				return NewValidationError(param.Name, nil, "required", "parameter is required")
			}
			continue
		}
		if param.Validation == nil {
			continue
		}
		if err := validator.applyValidationRules(param, value, args, commandValueString); err != nil {
			return err
		}
	}
	return nil
}

// buildExecutionConfig constructs execution configuration from parameters
func (h *CommandHandler) buildExecutionConfig(args map[string]any) ExecutionConfig {
	config := ExecutionConfig{
		Timeout:          180, // Default timeout
		KillGracePeriod:  5,
		CaptureStdout:    true,
		CaptureStderr:    true,
		UseShell:         false,
		ShellInterpreter: "/bin/sh",
	}

	// Process parameters in order. A static parameter takes its value from
	// the configuration alone; the caller's value is never read.
	for _, param := range h.command.Parameters {
		var value any
		var exists bool
		if !param.Static {
			value, exists = lookupArg(args, param.Name)
		}
		if !exists {
			if param.Default == nil {
				continue
			}
			value = param.Default
		}

		// Handle based on location
		switch param.Location {
		case ParameterLocationControl:
			h.handleControlParameter(&config, param.Name, value)

		case ParameterLocationArgument:
			h.handleArgumentParameter(&config, &param, value)

		case ParameterLocationArglist:
			h.handleArglistParameter(&config, value)

		case ParameterLocationEnvironment:
			h.handleEnvironmentParameter(&config, param.Name, value)

		case ParameterLocationStdin:
			h.handleStdinParameter(&config, value)
		}
	}

	// If no environment set, use current process environment
	if len(config.Env) == 0 {
		config.Env = os.Environ()
	}

	return config
}

// handleControlParameter handles execution control parameters
func (h *CommandHandler) handleControlParameter(config *ExecutionConfig, name string, value any) {
	switch name {
	case "executable":
		if str, ok := value.(string); ok {
			config.Executable = str
		}
	case "timeout":
		if num, ok := value.(float64); ok {
			config.Timeout = int(num)
		} else if num, ok := value.(int); ok {
			config.Timeout = num
		}
	case "kill_grace_period":
		if num, ok := value.(float64); ok {
			config.KillGracePeriod = int(num)
		} else if num, ok := value.(int); ok {
			config.KillGracePeriod = num
		}
	case "cwd":
		if str, ok := value.(string); ok {
			config.Cwd = str
		}
	case "use_shell":
		if b, ok := value.(bool); ok {
			config.UseShell = b
		}
	case "shell_interpreter":
		if str, ok := value.(string); ok {
			config.ShellInterpreter = str
		}
	case "capture_stdout":
		if b, ok := value.(bool); ok {
			config.CaptureStdout = b
		}
	case "capture_stderr":
		if b, ok := value.(bool); ok {
			config.CaptureStderr = b
		}
	case successExitCodesParam:
		// Checked when the configuration loads (see exitCodes).
		config.SuccessExitCodes, _ = exitCodes(value)
	}
}

// handleArgumentParameter handles command-line argument parameters
func (h *CommandHandler) handleArgumentParameter(config *ExecutionConfig, param *ParameterConfig, value any) {
	// Skip if value is nil/empty and parameter is optional
	if value == nil {
		return
	}

	// Handle boolean flags
	if param.Type == ParameterTypeBoolean {
		if b, ok := value.(bool); ok && b {
			// Add flag (parameter name IS the flag)
			config.Args = append(config.Args, param.Name)
		}
		return
	}

	// Convert value to string
	strValue := h.valueToString(value)
	if strValue == "" {
		return
	}

	// Handle prefix
	if param.Prefix != "" {
		// Add prefix and value as separate arguments
		config.Args = append(config.Args, param.Prefix, strValue)
	} else {
		// Add value only
		config.Args = append(config.Args, strValue)
	}
}

// handleArglistParameter handles array of arguments
func (h *CommandHandler) handleArglistParameter(config *ExecutionConfig, value any) {
	if arr, ok := value.([]any); ok {
		for _, item := range arr {
			if str := h.valueToString(item); str != "" {
				config.Args = append(config.Args, str)
			}
		}
	}
}

// handleEnvironmentParameter handles environment variables
func (h *CommandHandler) handleEnvironmentParameter(config *ExecutionConfig, name string, value any) {
	// Initialize env if needed
	if len(config.Env) == 0 {
		config.Env = os.Environ()
	}

	// Check if value is an object (map) containing multiple env vars
	if envMap, ok := value.(map[string]any); ok {
		for key, val := range envMap {
			strValue := h.valueToString(val)
			if strValue != "" {
				h.setEnvironmentVariable(config, key, strValue)
			}
		}
		return
	}

	// Otherwise, treat as single env var with parameter name as key
	strValue := h.valueToString(value)
	if strValue == "" {
		return
	}

	h.setEnvironmentVariable(config, name, strValue)
}

// setEnvironmentVariable adds or updates an environment variable
func (h *CommandHandler) setEnvironmentVariable(config *ExecutionConfig, name string, value string) {
	envVar := fmt.Sprintf("%s=%s", name, value)

	// Check if variable already exists and update it
	found := false
	for i, env := range config.Env {
		if strings.HasPrefix(env, name+"=") {
			config.Env[i] = envVar
			found = true
			break
		}
	}

	if !found {
		config.Env = append(config.Env, envVar)
	}
}

// handleStdinParameter handles stdin data
func (h *CommandHandler) handleStdinParameter(config *ExecutionConfig, value any) {
	config.Stdin = h.valueToString(value)
}

// valueToString converts a value to the string the command receives.
func (h *CommandHandler) valueToString(value any) string {
	return commandValueString(value)
}

// commandValueString converts a value to the string a command receives.
func commandValueString(value any) string {
	if value == nil {
		return ""
	}

	switch v := value.(type) {
	case string:
		return v
	case float64:
		// Check if it's an integer
		if v == float64(int(v)) {
			return strconv.Itoa(int(v))
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	case int:
		return strconv.Itoa(v)
	case bool:
		return strconv.FormatBool(v)
	default:
		return fmt.Sprintf("%v", v)
	}
}
