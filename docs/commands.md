 # Command Execution Guide

MCPFusion supports executing system commands and scripts through MCP tools. This enables AI clients to interact with command-line utilities, security tools, automation scripts, and any executable program.

## Table of Contents

- [Overview](#overview)
- [Quick Start](#quick-start)
- [Configuration Structure](#configuration-structure)
- [Parameter Locations](#parameter-locations)
- [Complete Examples](#complete-examples)
- [Response Format](#response-format)
- [Document Output](#document-output)
- [Best Practices](#best-practices)
- [Security Considerations](#security-considerations)

## Overview

Command execution in MCPFusion allows you to:

- **Execute Any Command**: Run system commands, scripts, or executables
- **Control Parameters**: Map MCP parameters to command arguments, flags, environment variables, or stdin
- **Manage Execution**: Configure timeouts, working directory, and execution environment
- **Capture Output**: Get structured responses with stdout, stderr, exit code, and execution time
- **Shell Support**: Run commands directly or through shell interpreters (bash, sh, etc.)

## Quick Start

### Basic Command Execution

Create a simple command tool:

```json
{
  "commands": {
    "basic_tools": {
      "name": "Basic Command Tools",
      "description": "Simple command execution examples",
      "commands": [
        {
          "id": "exec",
          "name": "Execute Shell Command",
          "description": "Execute arbitrary shell commands",
          "parameters": [
            {
              "name": "command",
              "description": "Shell command to execute",
              "type": "string",
              "required": true,
              "location": "argument"
            },
            {
              "name": "executable",
              "type": "string",
              "location": "control",
              "default": "/bin/sh",
              "static": true
            },
            {
              "name": "use_shell",
              "type": "boolean",
              "location": "control",
              "default": true,
              "static": true
            }
          ]
        }
      ]
    }
  }
}
```

This creates an MCP tool called `basic_tools_exec` that executes shell commands.

### Using the Tool

When an MCP client calls `basic_tools_exec`:

```json
{
  "command": "echo 'Hello World'"
}
```

Response:
```
Exit Code: 0
Execution Time: 0.012s
Status: Success

--- stdout ---
Hello World

--- stderr ---
(none)
```

## Configuration Structure

Commands are configured in a separate `commands` section at the root level of your JSON config:

```json
{
  "services": { ... },
  "commands": {
    "group_id": {
      "name": "Group Display Name",
      "description": "Group description",
      "commands": [
        {
          "id": "command_id",
          "name": "Command Display Name",
          "description": "Command description",
          "parameters": [ ... ]
        }
      ]
    }
  }
}
```

**Tool Naming**: MCP tools are named as `{group_id}_{id}`, where `{group_id}` is the command group's key in the `commands` map and `{id}` is the command's `id` field. For example, group `group_id` with command `command_id` gives the tool `group_id_command_id`.

### Command Configuration Fields

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `id` | string | Yes | Unique identifier for the command (used in tool name) |
| `name` | string | Yes | Display name for the MCP tool |
| `description` | string | Yes | Description shown to AI clients |
| `parameters` | array | Yes | Array of parameter configurations |
| `document` | object | No | Declares that the command's standard output is a document; see [Document Output](#document-output) |

### Arguments the Tool Does Not Define

A call may carry only the tool's published parameters: those not marked
`static`. A call carrying any other argument, including the name of a static
parameter, is refused before the command runs, with an error that names every
such argument and lists the ones the tool accepts:

```
validation failed for argument colour: not a parameter of this tool (accepted: name, note)
```

An argument whose value is `null` or an empty string counts as absent, as it
does for every parameter, and is not refused. To pass a new value to a
command, define a parameter for it.

## Parameter Locations

Parameters can be mapped to different parts of command execution using the `location` field:

### 1. `argument` - Command-Line Arguments

Maps parameters to command-line arguments. Supports prefixes for flag-style arguments.

**Without Prefix:**
```json
{
  "name": "target",
  "type": "string",
  "location": "argument",
  "required": true
}
```
Value `"example.com"` → Command: `nmap example.com`

**With Prefix:**
```json
{
  "name": "ports",
  "type": "string",
  "location": "argument",
  "prefix": "-p"
}
```
Value `"80,443"` → Command: `nmap -p 80,443`

**Boolean Flags:**
```json
{
  "name": "-v",
  "type": "boolean",
  "location": "argument"
}
```
Value `true` → Command: `nmap -v`
Value `false` → Flag not added

### 2. `arglist` - Array Arguments

Expands an array into multiple command-line arguments.

```json
{
  "name": "targets",
  "type": "array",
  "location": "arglist"
}
```
Value `["10.0.0.1", "10.0.0.2"]` → Command: `nmap 10.0.0.1 10.0.0.2`

### 3. `environment` - Environment Variables

Sets environment variables for command execution.

```json
{
  "name": "API_KEY",
  "type": "string",
  "location": "environment"
}
```
Value `"secret123"` → Sets `API_KEY=secret123` in environment

### 4. `stdin` - Standard Input

Sends data to command's standard input.

```json
{
  "name": "input_data",
  "type": "string",
  "location": "stdin"
}
```
Value `"test data"` → Piped to command's stdin

### 5. `control` - Execution Control

Controls how the command is executed. All control parameters are optional.

| Parameter Name | Type | Default | Description |
|----------------|------|---------|-------------|
| `executable` | string | - | Path to executable (required for non-shell commands) |
| `timeout` | integer | 300 | Timeout in seconds (max execution time) |
| `cwd` | string | - | Working directory for command execution |
| `kill_grace_period` | integer | 5 | On a timeout, seconds between SIGTERM and SIGKILL; 0 sends SIGKILL at once |
| `capture_stdout` | boolean | true | Whether to capture stdout |
| `capture_stderr` | boolean | true | Whether to capture stderr |
| `use_shell` | boolean | false | Execute through shell interpreter |
| `shell_interpreter` | string | `/bin/sh` | Shell to use when use_shell is true |
| `success_exit_codes` | array | - | Non-zero exit codes that count as a success (see below); must be static |

**Example:**
```json
{
  "name": "timeout",
  "type": "integer",
  "location": "control",
  "default": 60,
  "static": true
}
```

**Timeouts.** On Linux and macOS a command runs in its own process group.
When `timeout` passes, the whole group (the command and anything it started)
is sent SIGTERM; after `kill_grace_period` seconds whatever is still running
is sent SIGKILL and the command's output is closed. The call then returns
the timeout error with the output written so far. The same happens when the
server shuts down during a call.

**Success exit codes.** By default only exit code 0 is a success; any other
code makes the call an error result (see "Response Format"). A tool whose
non-zero code is a normal result lists it in `success_exit_codes`:

```json
{
  "name": "success_exit_codes",
  "type": "array",
  "location": "control",
  "default": [5],
  "static": true
}
```

A listed code gives a successful result, like exit code 0, with the code
shown in the text (`Exit Code: 5`, `Status: Success`), and a document for a
command with a `document` block. Exit code 0 is always a success, listed or
not. A timeout, a signal or a failure to start is always an error. The
parameter must be `static`, so a caller can never set it, and the
configuration is refused when it loads if it is not static, not of type
`array`, or its `default` is not a list of integers from 0 to 255.

## Complete Examples

### Example 1: Network Scanner (nmap)

```json
{
  "commands": {
    "security_tools": {
      "name": "Security Tools",
      "description": "Network security and reconnaissance tools",
      "commands": [
        {
          "id": "nmap",
          "name": "Network Port Scanner",
          "description": "Scan network hosts for open ports and services",
          "parameters": [
            {
              "name": "target",
              "description": "Target host or network (IP, domain, or CIDR)",
              "type": "string",
              "required": true,
              "location": "argument",
              "examples": ["192.168.1.1", "example.com", "10.0.0.0/24"]
            },
            {
              "name": "ports",
              "description": "Port specification (e.g., 80, 1-1000, 80,443)",
              "type": "string",
              "location": "argument",
              "prefix": "-p",
              "default": "1-1000"
            },
            {
              "name": "scan_type",
              "description": "Scan technique",
              "type": "string",
              "location": "argument",
              "validation": {
                "enum": ["-sS", "-sT", "-sU", "-sV"]
              },
              "default": "-sS"
            },
            {
              "name": "verbose",
              "description": "Enable verbose output",
              "type": "boolean",
              "location": "argument",
              "prefix": "-v"
            },
            {
              "name": "executable",
              "type": "string",
              "location": "control",
              "default": "/usr/bin/nmap",
              "static": true
            },
            {
              "name": "timeout",
              "type": "integer",
              "location": "control",
              "default": 300,
              "static": true
            },
            {
              "name": "capture_stdout",
              "type": "boolean",
              "location": "control",
              "default": true,
              "static": true
            },
            {
              "name": "capture_stderr",
              "type": "boolean",
              "location": "control",
              "default": true,
              "static": true
            }
          ]
        }
      ]
    }
  }
}
```

**Usage:**
```json
{
  "target": "192.168.1.1",
  "ports": "22,80,443",
  "scan_type": "-sV",
  "verbose": true
}
```

**Executed Command:**
```bash
/usr/bin/nmap -p 22,80,443 -sV -v 192.168.1.1
```

### Example 2: Script with Environment and Stdin

```json
{
  "commands": {
    "data_processing": {
      "name": "Data Processing Scripts",
      "description": "Custom data processing utilities",
      "commands": [
        {
          "id": "process_data",
          "name": "Process JSON Data",
          "description": "Process JSON data through custom script",
          "parameters": [
            {
              "name": "script_path",
              "description": "Path to processing script",
              "type": "string",
              "required": true,
              "location": "argument"
            },
            {
              "name": "config_file",
              "description": "Configuration file path",
              "type": "string",
              "location": "argument",
              "prefix": "--config"
            },
            {
              "name": "data",
              "description": "JSON data to process",
              "type": "string",
              "required": true,
              "location": "stdin"
            },
            {
              "name": "API_TOKEN",
              "description": "API token for external service",
              "type": "string",
              "location": "environment"
            },
            {
              "name": "LOG_LEVEL",
              "description": "Logging level",
              "type": "string",
              "location": "environment",
              "default": "INFO"
            },
            {
              "name": "executable",
              "type": "string",
              "location": "control",
              "default": "/usr/bin/python3",
              "static": true
            },
            {
              "name": "cwd",
              "type": "string",
              "location": "control",
              "default": "/opt/scripts",
              "static": true
            }
          ]
        }
      ]
    }
  }
}
```

**Usage:**
```json
{
  "script_path": "process.py",
  "config_file": "/etc/app/config.json",
  "data": "{\"records\": [1, 2, 3]}",
  "API_TOKEN": "secret123",
  "LOG_LEVEL": "DEBUG"
}
```

**Executed:**
```bash
cd /opt/scripts
API_TOKEN=secret123 LOG_LEVEL=DEBUG /usr/bin/python3 process.py --config /etc/app/config.json
# with stdin: {"records": [1, 2, 3]}
```

### Example 3: Metasploit with Shell Execution

```json
{
  "commands": {
    "exploit_tools": {
      "name": "Exploit Framework",
      "commands": [
        {
          "id": "metasploit",
          "name": "Metasploit Framework",
          "description": "Execute Metasploit modules with resource files",
          "parameters": [
            {
              "name": "module",
              "description": "Metasploit module path",
              "type": "string",
              "required": true,
              "location": "argument"
            },
            {
              "name": "resource_commands",
              "description": "Metasploit resource file commands (one per line)",
              "type": "string",
              "required": true,
              "location": "stdin"
            },
            {
              "name": "executable",
              "type": "string",
              "location": "control",
              "default": "msfconsole -q -r /dev/stdin",
              "static": true
            },
            {
              "name": "use_shell",
              "type": "boolean",
              "location": "control",
              "default": true,
              "static": true
            },
            {
              "name": "timeout",
              "type": "integer",
              "location": "control",
              "default": 600,
              "static": true
            }
          ]
        }
      ]
    }
  }
}
```

## Response Format

A command that exits with code 0 returns a successful result with this text:

```
Exit Code: 0
Execution Time: 0.245s
Status: Success

--- stdout ---
{stdout_content}

--- stderr ---
{stderr_content}
```

An empty stream shows `(none)`.

Any other outcome is an error result (`isError` in MCP; `IsError` and `Err`
for a host that embeds MCPFusion through `ToolSpecDefinitions`, with the text
in `Err`), as a failed API call is:

| Outcome | First line of the error |
|---------|-------------------------|
| Non-zero exit not in `success_exit_codes` | `command exited with code 3` |
| Not started (missing, not executable, permission denied) | `command could not be started: <reason>` |
| Killed by a signal | `command was killed by signal 9 (killed)` |
| Timed out | `command timed out after 60 seconds (configured timeout limit reached)` |

The first line is followed by a blank line and the same report as above, so
the model still sees the exit code and both streams. For example:

```
command exited with code 3

Exit Code: 3
Execution Time: 0.012s
Status: Failed

--- stdout ---
partial

--- stderr ---
broken
```

A command killed by a signal has a `Signal: 9 (killed)` line after the
status; one that could not be started has an `Error:` line; one that timed out
has `Status: Timed Out`. A host can read the details from the
`*fusion.CommandError` (`ExitCode`, `Signal`, `TimedOut`, `Stdout`, `Stderr`,
`Cause`). A non-zero code listed in `success_exit_codes` (see "control -
Execution Control") is a success instead.

## Document Output

A command whose standard output is a finished document, such as a report in
Markdown, can say so with a `document` block. A host that embeds MCPFusion
through `ToolSpecDefinitions` (Agency, for example) can then save the
document or deliver it to the user as a chat message or as a file, without
the model copying it out.

```json
{
  "id": "weather",
  "name": "Weather",
  "description": "Weather forecast for a location",
  "document": {
    "filename": "weather-{location}.md",
    "mimeType": "text/markdown",
    "deliver": "file"
  },
  "parameters": [
    {"name": "executable", "type": "string", "location": "control", "default": "/usr/local/bin/weather", "static": true},
    {"name": "location", "description": "City name", "type": "string", "required": true, "location": "argument"}
  ]
}
```

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `filename` | string | Yes | Suggested file name, with its extension. `{name}` is replaced with the value of the command parameter `name` (or its default). `{date}` and `{datetime}` are replaced with the server's local time of the call as `YYYYMMDD` and `YYYYMMDD-HHMM` (e.g. `weather-{location}-{date}.md`), unless the command has a parameter of that name. It must be a file name, not a path. |
| `mimeType` | string | No | Content type. When omitted it is taken from the file name's extension (`.md` is `text/markdown`). |
| `deliver` | string | No | What the host does when a call does not say: `return` (the output goes to the model), `show` (the text is shown to the user) or `file` (it is sent to the user as a file). When omitted the host decides. |

How it behaves:

- The document is the command's standard output alone, without the exit
  code, timing and stderr sections.
- The text response is unchanged and still contains everything, so a client
  that ignores documents sees no difference. The MCP server's own transports
  return the text only.
- No document is produced when the command fails, times out or writes
  nothing to standard output. A command that fails or times out returns an
  error result (see "Response Format").
- A parameter value put into the file name keeps only letters, digits, `_`
  and `-`; anything else becomes `-`. The host chooses the folder and may
  change the name.
- A `document` block with a missing or path-like `filename`, a placeholder
  that names no parameter and is not `{date}` or `{datetime}`, or an unknown `deliver` fails configuration
  validation.

## Best Practices

### 1. Use Static Parameters for Security

Mark security-critical parameters as `static: true` so they cannot be changed by MCP clients:

```json
{
  "name": "timeout",
  "type": "integer",
  "location": "control",
  "default": 60,
  "static": true
}
```

A static parameter is left out of the tool's schema and always takes its
`default` from the configuration; a static parameter with no `default` is
not passed to the command at all. A call that names a static parameter is
refused before the command runs, like a call with any other argument the tool
does not define (see [Arguments the Tool Does Not Define](#arguments-the-tool-does-not-define)).

### 2. Set Reasonable Timeouts

Always configure timeouts to prevent hanging commands:

```json
{
  "name": "timeout",
  "location": "control",
  "default": 300,
  "static": true
}
```

### 3. Use Absolute Paths

Specify full paths to executables for security and predictability:

```json
{
  "name": "executable",
  "default": "/usr/bin/nmap",
  "static": true
}
```

### 4. Validate Input

Restrict what a caller may pass with the parameter's `validation` rules:
`enum` (a fixed set of values), `pattern` (a regular expression),
`minLength`/`maxLength`, `minimum`/`maximum` (for numbers) and `format`
(such as `email` or `date`):

```json
{
  "name": "style",
  "type": "string",
  "location": "environment",
  "default": "plain",
  "validation": {
    "enum": ["plain", "loud"]
  }
}
```

The rules are published in the tool's schema, and a call that breaks one is
refused before the command runs, with an error that names the parameter, the
rule and the value given:

```
validation failed for parameter style: value must be one of: plain, loud (value: weird)
validation failed for parameter code: value does not match pattern: ^[A-Z]{4}$ (value: cyyz)
```

Command tools use the validator endpoint tools use, so the rules behave the
same way (see `docs/config.md`, "Validation Rules"). The `enum` match is exact
and case-sensitive, on the value as the command would receive it (a number
`2` and a string `"2"` are the same); `pattern`, the lengths and `format`
apply to string values, and `minimum`/`maximum` to numbers (a value that is
not a number is passed to the command as before). An argument that is
absent or empty is not checked: the
default is used as configured. A static parameter is not checked, since
callers cannot set it.

The rules must be inside `validation`. An `enum`, `pattern` or other rule at
the parameter's top level is ignored, and the load reports it as a warning,
as it does a `default` that is not one of the `enum` values (see
`docs/config.md`, "Load warnings").

A `format` the engine does not know is a hint only (see `docs/config.md`,
"Formats").

### 5. Document Parameters Clearly

Provide clear descriptions and examples:

```json
{
  "name": "ports",
  "description": "Port specification: single port (80), range (1-1000), or list (80,443,8080)",
  "examples": ["80", "1-1000", "80,443,8080"]
}
```

### 6. Group Related Commands

Organize commands into logical groups:

```json
{
  "commands": {
    "security_scanners": { ... },
    "data_processing": { ... },
    "system_utilities": { ... }
  }
}
```

## Security Considerations

### Trusted Client Model

MCPFusion's command execution is designed for **trusted client environments only**:

- **No Sandboxing**: Commands execute with full server privileges
- **No Command Filtering**: Arbitrary command execution if configured
- **No Output Sanitization**: Raw stdout/stderr returned to clients

### Security Best Practices

1. **Use Multi-Tenant Authentication**: Always require API tokens
2. **Restrict Executable Paths**: Use static parameters with absolute paths
3. **Limit Timeout Values**: Prevent resource exhaustion
4. **Validate All Input**: Use patterns, enums, and validation rules
5. **Run with Least Privilege**: Execute MCPFusion with minimal required permissions
6. **Monitor Execution**: Log all command executions for audit trails
7. **Network Isolation**: Run in isolated network environments when possible

### What NOT to Do

❌ **Never expose unrestricted command execution to untrusted clients**
```json
// DANGEROUS - allows arbitrary commands
{
  "name": "command",
  "location": "argument",
  "required": true
}
```

❌ **Never allow clients to override security parameters**
```json
// DANGEROUS - client can disable timeout
{
  "name": "timeout",
  "location": "control",
  "static": false  // BAD!
}
```

❌ **Never use shell execution for untrusted input**
```json
// DANGEROUS - shell injection risk
{
  "name": "use_shell",
  "default": true,
  "static": false  // BAD!
}
```

### Recommended Configuration Template

Safe command configuration template:

```json
{
  "id": "safe_tool",
  "name": "Safe Tool",
  "parameters": [
    {
      "name": "safe_param",
      "type": "string",
      "location": "argument",
      "validation": {
        "pattern": "^[a-zA-Z0-9._-]+$"
      },
      "required": true
    },
    {
      "name": "executable",
      "type": "string",
      "location": "control",
      "default": "/usr/local/bin/safe-tool",
      "static": true
    },
    {
      "name": "timeout",
      "type": "integer",
      "location": "control",
      "default": 60,
      "static": true
    },
    {
      "name": "use_shell",
      "type": "boolean",
      "location": "control",
      "default": false,
      "static": true
    }
  ]
}
```

## Examples

Complete working examples are available in:

- **Kali Linux Tools**: `/configs/kali.json`
- **Arbitrary Comments**: `/configs/commands.json`

## Additional Resources

- [Configuration Guide](config.md) - General configuration documentation
- [Token Management](TOKEN_MANAGEMENT.md) - Authentication setup
- [Testing Guide](../tests/README.md) - Testing your commands
- [Architecture](../fusion/README.md) - System design overview

Copyright (c) 2025-2026 Tenebris Technologies Inc. See LICENSE for details.

