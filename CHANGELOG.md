# Changelog

Breaking changes to exported identifiers, signatures or behaviour, for the
applications that import MCPFusion packages.

## 0.4.22

### Security

- **BREAKING** Text a remote service sent is no longer part of MCPFusion's
  authentication and network error messages, so a host that shows an error
  to a model no longer passes it a hostile service's words unmarked. Before,
  a failed session_jwt login or refresh, OAuth2 token, token refresh or
  device code request (including the `oauth2_external` refresh) ended in
  `... failed with status 403: <response body>`, and a failed connection
  ended with net/http's text, which can quote the server's malformed reply,
  a certificate's names or a redirect target. Now:
  - A failure status during authentication is a new
    `*fusion.RemoteResponseError` (`Op`, `StatusCode`, `Body`). Its message
    is `login request failed with status 403` (`refresh request`,
    `token request`, `token refresh request`, `device code request`); the
    body is only in `Body`. The wrapping errors keep `%w`, so `errors.As`
    finds it from the error a tool call returns.
  - `(*fusion.NetworkError).Error()` is `network error for <method> <url>:
    <message>`, followed by `connection refused`, `timeout`,
    `request canceled`, `no such host`, `DNS lookup failed`,
    `TLS certificate verification failed`, `TLS handshake failed`,
    `connection closed by the server` or the operating system's text for
    the error number when the cause is one of those, and by nothing
    otherwise. A request MCPFusion sends for a tool now has the `Message`
    `request failed` instead of the transport error's text. The new
    `CauseText()` returns the cause's text.
  - A transport failure during authentication (`failed to send login
    request` and the like) is now a `*fusion.NetworkError` instead of a
    plain wrapped error. For a session_jwt login it names the configured
    `loginURL` template, so a credential substituted into the URL no longer
    appears in the message.
  - The new `fusion.RemoteText(err) (string, bool)` returns the remote text
    from anywhere in an error chain: a `RemoteResponseError`'s `Body`, or
    else a `NetworkError`'s `CauseText()`. It does not cover `APIError`
    (whose body was never in its message; read `APIError.Response`) or
    `CommandError` (whose message includes the command's output by design).

  Migration: code that matched the old message text (the response body, or
  net/http's wording such as `malformed HTTP response`) must use
  `errors.As` with `*fusion.RemoteResponseError` or `*fusion.NetworkError`,
  or `fusion.RemoteText`, instead. To show the remote text to a model, wrap
  what `RemoteText` returns as untrusted content. The logs still record the
  response body as before.

## 0.4.21

### Added

- `fusion.CommandError`, the error a command tool returns when its command
  does not exit with code 0 (see Changed), and `ExecutionResult.Signal`, the
  signal that killed a command, as `9 (killed)`.
- Configuration load warnings. A file still loads, exactly as before, when a
  parameter has `enum`, `pattern`, `minLength`, `maxLength`, `minimum`,
  `maximum` or `format` beside `validation` instead of inside it (the key
  stays ignored), or a `default` that is not one of its `validation.enum`
  values (it is still used when a call leaves the parameter out). Each such
  parameter is now reported as a `fusion.ConfigWarning` (`File`, `Service` or
  `CommandGroup`, `Tool`, `Parameter`, `Keys`, `Message`; `String()` gives
  one line), for example `configs/trello.json: service trello, tool
  trello_create_label, parameter color: "enum" is ignored outside
  "validation"; move it under "validation" to enforce it, or delete it`.
  The warnings are in the new `Config.Warnings`, and are returned by the new
  `(*Fusion).ConfigWarnings()` and `(*config.Manager).ConfigWarnings()`. They
  are logged at WARN wherever a logger is available (one summary line per
  file, then one line per warning): by the stand-alone server at start-up,
  `WithJSONConfig`, `WithJSONConfigData`, `WithConfigDir` and
  `(*Fusion).ReloadConfig`. Warnings also cover a `default` outside the
  parameter's `minimum`/`maximum`, a range on a parameter that is not
  `number` or `integer`, a `format` on one that is not `string`, and an
  unknown `format`. The new `fusion.LogConfigWarnings` logs a list
  the same way. Every configuration shipped up to 0.4.20 loads; the
  `microsoft365.json`, `trello.json` and `google-workspace.json` shipped up
  to 0.4.20 produce warnings, and those shipped now produce none.

- A command can list the non-zero exit codes that count as a success, with
  a new control parameter `success_exit_codes`: `"type": "array"`,
  `"location": "control"`, `"static": true` and a `default` that is a list
  of integers from 0 to 255, e.g. `[1]` for a `grep` search, where exit
  code 1 means no line matched. Exit code 0 is always a success,
  listed or not. A listed code gives a successful result like exit code 0
  (`Status: Success`, the exit code shown in the text, and the document
  for a command with a `document` block); any other code is still an error
  result, as are a timeout, a signal and a failure to start. Without the
  parameter only 0 succeeds. It must be static, so a caller can never set
  it (naming it in a call is refused), and configuration loading fails on
  one that is not static, not of type `array`, or whose `default` is not a
  list of exit codes. `ExecutionConfig.SuccessExitCodes` and
  `ExecutionResult.AcceptedExitCode` are new.

### Changed

- **BREAKING** A command tool whose command does not exit with code 0 now
  returns an error result instead of a successful one. This covers a command
  that could not be started (executable missing, not executable, permission
  denied), exited with a non-zero code, or was killed by a signal; a timeout
  was already an error. An MCP client now gets `isError: true`; a host using
  `ToolSpecDefinitions` gets `IsError` and `Err` set and an empty `ForLLM`,
  as for a failed API call; the handlers in `RegisterTools` return an empty
  string and the error. The error is a `*fusion.CommandError` (fields
  `ExitCode`, `Signal`, `TimedOut`, `Stdout`, `Stderr`, `Cause`) whose text is
  a first line saying what happened (`command exited with code 3`, `command
  could not be started: ...`, `command was killed by signal 9 (killed)`,
  `command timed out after 60 seconds (configured timeout limit reached)`),
  a blank line, and the same report a successful call returns: exit code,
  execution time, status, standard output and standard error. A timeout
  error used to carry only its first line over MCP; it now carries the
  report too, so the output written before the timeout is no longer lost.
  A command that exits 0 is unchanged, as is one that exits with a code its
  `success_exit_codes` lists (see Added). Migration: a host or prompt that
  read `Status: Failed` or the exit code from a successful result must treat
  the error result as the failure; the same text is in the error. A command
  whose non-zero exit code is a normal result (a scanner's "found
  something", grep's "no match") should list it in `success_exit_codes`.
- **BREAKING** A command tool now applies a parameter's `validation.pattern`,
  `validation.minLength` and `validation.maxLength` to the caller's argument
  before the command runs, with the validator endpoint tools use (`enum` was
  already applied). A call that breaks one fails with a
  `*fusion.ValidationError` reading, for example, `validation failed for
  parameter code: value does not match pattern: ^[A-Z]{4}$ (value: cyyz)`.
  As for endpoint tools, `pattern` and the lengths apply to strings, an
  ISO date given for the pattern `^\d{8}$` is converted to `YYYYMMDD`, and
  absent, empty and static arguments are not checked. Migration: correct
  the rule, or the call.
- **BREAKING** `validation.minimum`, `validation.maximum` and
  `validation.format` are now enforced, for endpoint and command tools
  alike; they were hints. The bounds are inclusive and apply to `number` and
  `integer` parameters, to numbers and numeric strings; a value that is not
  a number is handled as before (an endpoint tool refuses it as `expected
  number type`, a command tool passes it on). The formats enforced are
  `date`, `date-time` and `time` (RFC 3339), `email` (a bare address),
  `uri` and `url` (absolute, with a host), `uuid`, `ipv4`, `ipv6` and
  `hostname`, on `string` parameters, checked on the value as sent; their
  exact definitions are in `docs/config.md`, "Formats". A call that breaks
  one fails with a `*fusion.ValidationError`, for example `validation
  failed for parameter $top: must be at most 1000 (value: 2000)` or
  `validation failed for parameter day: value must be an RFC 3339 date
  (YYYY-MM-DD), such as 2026-01-31 (value: 31/01/2026)`. The MCP tool
  schema now carries `minimum`, `maximum` and `format` as JSON Schema
  keywords (they were only in the description). Configuration loading now
  fails when `minimum` is greater than `maximum`, and warns (see Added) on a
  default outside its range, a range on a non-numeric parameter, a format on
  a non-string parameter and an unknown format, none of which is enforced
  except the range on the call. Migration: widen or remove a range or
  format that refuses values the service accepts, or correct the call. The
  ranges in the configurations shipped up to 0.4.20 are now enforced if an
  install still has those files; see the next entry for the ones that were
  too narrow.
- Shipped configuration ranges, checked against each service's
  documentation before being enforced. Corrected: `wxus` `geocode` `limit`
  is now 1-40 (Nominatim's maximum; it was 1-10), and `wxca` `city_search`,
  `city_list` and `city_near_coordinates` `limit` are now 1-10000 (the
  GeoMet OGC API maximum; they were 1-100 and 1-500). Removed, because the
  service documents no such limit or accepts more: the maximum of 1000 on
  `$top` for the Microsoft 365 calendar, calendar list, mail folder,
  contact and file tools (kept for the message tools, where Graph documents
  1-1000); the minimum on `reminderMinutesBeforeStart`; the minimum on the
  Traccar `deviceId`; the Trello `search` `cards_limit` and `boards_limit`
  and `get_board_actions` `limit` ranges; the maximum on Elasticsearch
  `size` (the index's `max_result_window` decides); and the Google contacts
  search `pageSize` range (Google caps larger values at 30 rather than
  refusing them). The descriptions keep the guidance.
- **BREAKING** Configuration loading now fails on a command parameter whose
  `validation.pattern` does not compile or whose `validation.minLength` is
  negative or greater than `maxLength`, as it already did for endpoint
  parameters (such a rule is now applied to command calls, where it would
  fail every call). No configuration shipped up to 0.4.20 is affected.
  Migration: correct the rule.
- `configs/microsoft365.json`: `showAs`, `importance` and
  `onlineMeetingProvider` now have their allowed values under `validation`,
  so they are published in the tool schema and enforced. The `$orderby`
  parameters lose their top-level list, which was ignored and was narrower
  than what Microsoft Graph accepts; their descriptions give examples
  instead, and any value is still passed through.
- `configs/trello.json`: `trello_get_board_lists` `filter` now enforces
  `all`, `closed`, `none` or `open`. The ignored lists on
  `trello_get_member_boards` `filter` (which takes a comma-separated list)
  and `trello_create_label` `color` are removed and described instead; any
  value is still passed through.
- `configs/google-workspace.json`: the Drive `orderBy` enum now holds every
  sort key Google documents, including `name_natural`, each also with
  ` desc`. A call with `modifiedTime desc` (the default) or another
  descending order was refused before.
- `configs/schema.json` no longer lists `enum` and `pattern` as parameter
  properties; they belong in `validation`.
- **BREAKING** `configs/commands.json` no longer defines the
  `general_commands_exec` and `general_commands_exec_direct` tools, which
  ran any command a caller gave (through `/bin/sh`, or any executable by
  path). It is now a teaching example, the `examples` group, with six
  read-only tools: `examples_uptime`, `examples_date`,
  `examples_disk_usage`, `examples_echo`, `examples_word_count`, and
  `examples_search_text`; `docs/commands.md` walks through it. A copy of
  the old file in an existing install keeps working unchanged. Anyone who
  wants a tool that runs any command must now write one deliberately;
  `docs/commands.md` ("The Shipped Example") says why it is not shipped.

### Removed

- One command configuration that was shipped in `configs/` is no longer
  included. A copy in an existing install keeps working unchanged.

### Fixed

- A command tool now refuses a call that leaves out a parameter marked
  `"required": true` (or gives it as `null` or an empty string), with
  `validation failed for parameter <name>: parameter is required`, as an
  endpoint tool does. The command used to run without it.

- A command tool's timeout now stops the command when it is due. It used to
  wait until every process the command started had closed its output, so
  `sh -c "...; sleep 10"` with a 1 second timeout took 10 seconds, and a
  background child could keep running after the call returned. On Linux and
  macOS a command now runs in its own process group: on a timeout (or when
  the server shuts down) the group is sent SIGTERM, and after
  `kill_grace_period` seconds (default 5) anything still running in it is
  sent SIGKILL and the command's output is closed, keeping what was written
  so far. `kill_grace_period` was documented but had no effect before; 0
  now means SIGKILL at once.

## 0.4.20

### Security

- A parameter marked `"static": true` now always takes the value in the
  configuration file. A caller could previously replace it by sending an
  argument of the same name, even though static parameters are hidden from the
  tool's schema: for a command tool, that included the program to run
  (`executable`), its `timeout`, shell use, static arguments, and static
  environment values; for an API tool, a static body field, file path, or file
  name in a multipart (file upload) request, so a caller could have a
  different local file read and uploaded. A command tool now refuses such a
  call (see the next entry); an API tool ignores the caller's value and sends
  the configured one.

### Changed

- **BREAKING** A command tool now refuses a call carrying an argument it does
  not define, before the command runs. This includes the name of a static
  parameter, which is not one of the tool's arguments. The error names every
  such argument and lists the accepted ones, for example `validation failed
  for argument colour: not a parameter of this tool (accepted: name, note)`.
  Such arguments used to be accepted and ignored (or, for a static parameter,
  used). An argument whose value is `null` or an empty string counts as
  absent and is not refused. Migration: remove the argument from the call, or
  define it as a parameter in the command's configuration. API tools are
  unchanged and still ignore arguments they do not define.

- **BREAKING** A command tool now refuses a call whose argument is not one of
  the values in its parameter's `validation.enum`, before the command runs.
  The call fails with a `*fusion.ValidationError` (rule `enum`) reading, for
  example, `validation failed for parameter style: value must be one of:
  plain, loud (value: weird)`, and the tool result is an error. Such a value
  used to be passed to the command. The match is exact and case-sensitive on
  the value as the command receives it; an absent or empty argument is not
  checked and its default is used as before. Endpoint tools already refused
  such values and are unchanged. Migration: a host or configuration that
  relied on passing other values must add them to the enum or remove the
  enum.

## 0.4.19

### Added

- A command's `document.filename` may use `{date}` and `{datetime}`, which
  are replaced with the server's local time of the call as `YYYYMMDD` and
  `YYYYMMDD-HHMM`. A command parameter called `date` or `datetime` still
  takes precedence. See `docs/commands.md`, "Document Output".

## 0.4.18

### Added

- A command can declare that its standard output is a document, with a new
  optional `document` block in its configuration: `filename` (required;
  `{name}` is replaced with the value of the command parameter `name`),
  `mimeType` and `deliver` (`return`, `show` or `file`). See
  `docs/commands.md`, "Document Output".
- `ToolSpecDefinitions` sets `toolspec.ToolDefinition.Document` for such a
  command, and its handler returns standard output in
  `toolspec.Result.Documents` when the command succeeds with output. The
  result's `ForLLM` is unchanged and complete, so a host that ignores
  documents sees no difference. The MCP server's transports return the text
  only, as before.
- `global.ToolDefinition` has two new optional fields, `Document`
  (`*global.DocumentOutput`) and `DocumentHandler`
  (`global.DocumentToolHandler`), with the new type `global.Document`.
  `(*CommandHandler).HandleDocument` is `Handle` plus the documents.
  `CommandConfig` has the new field `Document`
  (`*CommandDocumentConfig`).

### Changed

- Configuration validation now checks each command's `document` block and
  fails on a missing or path-like `filename`, a placeholder that names no
  parameter of the command, or an unknown `deliver`. Commands without the
  block are not affected.
- Requires `go.bison9.com/agent` v0.2.7.

## 0.4.17

### Changed

- **Breaking:** command tools are renamed from `command_<id>` to
  `<group>_<id>`, where `<group>` is the command group's key in the
  `commands` map. For example, a group `weather` with a command `weather`
  was `command_weather` and is now `weather_weather`. The group key now works
  as a tool name prefix the same way a service key does, so a host that grants
  tools by prefix can grant a command group. To migrate, replace every
  `command_<id>` tool name in clients, prompts, allow lists and tool grants
  with `<group>_<id>`, and grant command groups by their group key.
  In `ToolSpecDefinitions`, a command tool's `Group` was `command` for every
  command tool and is now its group key; command tools never take a
  service's `RevealTogether`. The native tool prefixes Fusion registers with
  a config manager are now the command group keys instead of `command`.

### Added

- `(*Fusion).CommandGroupNames()` returns the keys of the loaded command
  groups, like `ServiceNames()` does for services, in unspecified order; it
  returns an empty slice when no configuration is loaded.

## 0.4.13

### Module path

- **Breaking:** the module moved from `github.com/PivotLLM/MCPFusion` to
  `go.bison9.com/mcpfusion`, and the nested module from
  `github.com/PivotLLM/MCPFusion/cmd/auth` to
  `go.bison9.com/mcpfusion/cmd/auth`. The API is unchanged; importers must
  switch their imports to the new paths.
- `configs/wxus.json` now sends
  `MCPFusion (https://github.com/BisonNine/mcpfusion)` as the default
  `User-Agent`.

### Dependencies

- **Breaking:** the `toolspec` package moved, unchanged in API, from
  `github.com/PivotLLM/toolspec` to `go.bison9.com/agent/toolspec` (module
  `go.bison9.com/agent`). The `toolspec` types in MCPFusion's API, such as the
  `toolspec.DataStore` taken by `NewDataStoreTokenStore`, now come from the new
  path, so importers must switch their own imports to
  `go.bison9.com/agent/toolspec`.
- Requires Go 1.27.4.

## 0.4.11

### Changed

- **A JSON response over the response size limit is shortened, not refused.**
  A response larger than `fusion.WithMaxResponseBytes` (1 MB by default) used
  to be replaced whole by the text `Response too large (...)`, so one long
  text value, such as the HTML body of an e-mail, made its whole record
  unreadable. The longest text values are now cut, longest first, until the
  response fits. The result is valid JSON: every key, number, list element
  and object is as the API returned it, each cut value ends with
  ` ... [truncated: first N of M characters]`, and a response that is a JSON
  object gets a `_truncated` member (`note`, `limit_bytes`, `original_bytes`,
  and `fields` with each cut value's `path`, `original_chars` and
  `kept_chars`; at most 50, the rest counted in `more_fields`). A response
  that is a JSON list keeps its shape and has only the markers. Nothing is
  ever dropped: a response that is too large because it holds many records
  is still refused, with the text `Response too large (..., even with its
  long text values shortened. Request fewer records or fields and try
  again.`. Callers that matched the old refusal text for a single large
  record now get JSON instead; `text` and `binary` responses are unchanged.
- `configs/microsoft365.json`: `mail_read_message` now always asks Microsoft
  Graph for the message body as plain text (a static `Prefer:
  outlook.body-content-type="text"` header), so `body.content` is text and
  `body.contentType` is `text`, not HTML. A caller that needs the HTML must
  use its own copy of the config without that parameter.

### Added

- `configs/microsoft365.json`: `mail_folder_messages` takes `$orderby`
  (exposed as `orderby`), with the same values as `mail_read_inbox` and no
  default, so a folder can be listed oldest first and paged with `$skip`.

## 0.4.10

### Changed

- `configs/wxus.json` now sends `MCPFusion (https://github.com/PivotLLM/MCPFusion)`
  as its default `User-Agent` to Nominatim and the National Weather Service.

## 0.4.9

### Security

- Folders created by `fusion` and `hub` when saving downloaded content now get
  their mode through a descriptor opened on the new folder, not by path. If a
  symlink or another entry replaces the folder between its creation and the
  mode change, the save fails instead of changing the permissions of whatever
  the path now points to.

## 0.4.8

### Fixed

- The modes set by `fusion.WithFileModes`, `hub.WithFileModes` and
  `hub.FormatOptions.DirMode`/`FileMode` are now applied exactly, whatever the
  process umask. Previously the umask narrowed them (0770/0660 became
  0750/0640 under umask 022), so a group-writable configuration did not take
  effect. Folders that already exist are still left as they are.

## 0.4.7

### Added

- `fusion.WithFileModes(dir, file fs.FileMode)` and
  `hub.WithFileModes(dir, file fs.FileMode)` set the permissions for
  directories and files created when saving downloaded content. Defaults are
  0750 and 0640 (`global.DefaultDirMode`, `global.DefaultFileMode`), as
  before; a zero value keeps the default.
- `hub.FormatOptions` gains `DirMode` and `FileMode`; zero means the default.

## 0.4.6

### Dependencies

- Requires Go 1.27.2.
- `github.com/tenebris-tech/mlogger` v0.0.5: the `*Fields` methods now take a
  message first (`InfoFields(msg string, args ...any)`). `global.Logger`
  implementations must be updated to match.
- `github.com/mark3labs/mcp-go` v1.2.1 (was v0.55.1).
- `github.com/PivotLLM/toolspec` v0.4.0.

### Log format

- Per-request log lines now begin with `request` before the key=value fields
  (`request method=… path=…`).

### Error strings

String length validation errors now state which limit was exceeded and its
value (previously the limits were printed as pointer addresses):

- `string length must be between %d and %d (actual: %d)`
  → `string length %d is less than minimum %d` or `string length %d exceeds maximum %d`

## 0.4.5

### Identity and behaviour

- Removed `global.AppName` and `global.AppVersion`. The application identity
  now lives in the `app` package; use `app.Name()`, `app.Version()` (display)
  or `app.SemVer()` (protocol handshakes and comparisons).
- `-debug` now defaults to false. Deployments that relied on debug logging
  must pass `-debug` (for example in `mcpfusion.service`).
- `mcpserver.MCPServer.Start()` now returns an error when the listen address
  cannot be opened, instead of running with nothing listening.
- The auth helper is built as `fusion-auth` (was `fusion-oauth`) and sends
  User-Agent `fusion-auth/<version>`.
- Removed `fusion.InMemoryCache` (deprecated, empty).

### Error strings

Callers that match on the exact text must be updated:

- `hub service '%s' is currently unavailable. The server will automatically reconnect`
  → `hub service '%s' is unavailable (reconnecting automatically)`
- `this tool performs a destructive operation and is currently disabled. Set the MCP_FUSION_ALLOW_DESTRUCTIVE environment variable to 'true' to enable destructive tools`
  → `destructive operations are disabled (set MCP_FUSION_ALLOW_DESTRUCTIVE=true to allow)`
- `no stored token found for this service. Please run fusion-auth to authenticate.`
  (`OAuth2ExternalStrategy.Authenticate`) → `no stored token for this service (authenticate with fusion-auth)`
- `no user ID associated with this API key — link with: mcpfusion -user-link <user_id>:<key_hash>`
  → `no user ID linked to this API key (link with mcpfusion -user-link <user_id>:<key_hash>)`

### `fusion.New`

- `fusion.New(options ...Option) *Fusion` → `fusion.New(options ...Option) (*Fusion, error)`.
  An auth manager without a cache now returns an error instead of panicking.

### Logger is now a `WithLogger` option

- Each of `fusion`, `hub` and `mcpserver` has one `WithLogger(global.Logger)`,
  returning a `LoggerOption` accepted by the package's main constructor and its
  other constructors. With no logger (or nil) components log nothing;
  `mcpserver.New` still requires one.
- New exported types: `fusion.ComponentOption`, `fusion.LoggerOption`,
  `hub.ClientOption`, `hub.LoggerOption`, `mcpserver.TransportOption`,
  `mcpserver.LoggerOption`.
- `fusion.Option`, `hub.HubOption` and `mcpserver.Option` are now interfaces
  instead of function types. Options built from raw functions no longer
  compile; the `With…` functions are unchanged.
- `fusion.WithLogger` and `mcpserver.WithLogger` now return `LoggerOption`.
- **fusion** (replace a positional `logger` with a trailing `fusion.WithLogger(logger)`):
  - `NewCommandExecutor(opts ...ComponentOption)`
  - `NewMultiTenantAuthManager(database TokenStore, cache Cache, opts ...ComponentOption)`
  - `NewOAuth2DeviceFlowStrategy(httpClient *http.Client, opts ...ComponentOption)`
  - `NewBearerTokenStrategy(opts ...ComponentOption)`
  - `NewAPIKeyStrategy(opts ...ComponentOption)`
  - `NewBasicAuthStrategy(opts ...ComponentOption)`
  - `NewSessionJWTStrategy(httpClient *http.Client, opts ...ComponentOption)`
  - `NewUserCredentialsStrategy(opts ...ComponentOption)`
  - `NewOAuth2ExternalStrategy(httpClient *http.Client, opts ...ComponentOption)`
  - `NewDatabaseCache(database TokenStore, opts ...ComponentOption)`
  - `NewDatabaseCacheWithDefaultTTL(database TokenStore, defaultTTL time.Duration, opts ...ComponentOption)` (TTL moves before the options)
  - `NewDataStoreTokenStore(ds toolspec.DataStore, opts ...ComponentOption)`
  - `NewMetricsCollector(enabled bool, opts ...ComponentOption)` (was `(logger, enabled)`)
  - `NewTimeTokenProcessor(opts ...ComponentOption)`
  - `NewValidator(opts ...ComponentOption)`
  - `NewMapper(opts ...ComponentOption)`
  - `NewRetryExecutor(config *RetryConfig, opts ...ComponentOption)`
  - `NewCircuitBreaker(config *CircuitBreakerConfig, opts ...ComponentOption)`
- **hub:**
  - `NewSSEClient(config *fusion.ServiceConfig, opts ...ClientOption)`
  - `NewHTTPClient(config *fusion.ServiceConfig, opts ...ClientOption)`
  - `NewStdioClient(config *fusion.ServiceConfig, opts ...ClientOption)`
  - `NewMCPClientManager(serviceName string, opts ...ClientOption)`
  - `NewHubProvider(configs map[string]*fusion.ServiceConfig, opts ...HubOption)` (logger via `hub.WithLogger`)
- **mcpserver:**
  - `NewAuthenticatedTransport(underlying http.Handler, middleware func(http.Handler) http.Handler, opts ...TransportOption)`
    (was `underlying MCPServerTransport` with a positional logger; it can no longer return nil)
  - `NewExtendedTransport(sseTransport, httpTransport MCPServerTransport, oauthEngine OAuthRouteProvider, authMiddleware func(http.Handler) http.Handler, opts ...TransportOption)`
  - New methods `(*AuthenticatedTransport).Serve(net.Listener) error` and
    `(*ExtendedTransport).Serve(net.Listener) error`.

### Removed `Get` prefixes

**config**
- `Manager.GetService` → `Service`
- `Manager.GetAllServices` → `Services`
- `Manager.GetServiceNames` → `ServiceNames`
- `Manager.GetAvailableServices` → `AvailableServices`
- `Manager.GetServiceAuthConfig` → `ServiceAuthConfig`
- `Manager.GetConfig` → `Config`
- `Manager.GetCommand` → `Command`
- `Manager.GetAllCommands` → `Commands`
- `Manager.GetCommandGroupNames` → `CommandGroupNames`

**db** (the same renames apply to the `db.Database` interface)
- `DB.GetUser` → `LoadUser`
- `DB.GetUserByAPIKey` → `LookupUserByAPIKey`
- `DB.GetOAuthToken` → `LoadOAuthToken`
- `DB.GetKnowledge` → `LoadKnowledge`
- `DB.GetTenantInfo` → `LoadTenantInfo`
- `DB.GetTenantResourceCount` → `CountTenantResources`
- `DB.GetCredentials` → `LoadCredentials`
- `DB.GetCredentialsByType` → `LoadCredentialsByType`
- `DB.GetAPITokenMetadata` → `LoadAPITokenMetadata`

**fusion**
- `APIError.GetCategory` removed; use the `Category` field
- `NetworkError.GetRetryAfter` → `RetryDelay`
- `GetBodyEncoder` → `LookupBodyEncoder`
- `AuthenticationError`, `ConfigurationError`, `ValidationError`: `GetUserFriendlyMessage` → `UserFriendlyMessage`
- `AuthStrategy.GetAuthType` → `Type` (interface and all seven strategies)
- `TokenInfo.GetAuthorizationHeader` → `AuthorizationHeader`
- `MetricsCollector`: `GetServiceMetrics` → `ServiceMetrics`, `GetAllMetrics` → `AllMetrics`, `GetGlobalMetrics` → `GlobalMetrics`, `GetErrorRate` → `ErrorRate`
- `MultiTenantAuthManager`: `GetUserCredentials` → `LoadUserCredentials`, `GetToken` → `AcquireToken`, `GetRegisteredStrategies` → `RegisteredStrategies`, `GetTenantTokens` → `ListTenantTokens`
- `DatabaseCache.GetStats` → `Stats`
- `TimeTokenProcessor.GetSupportedTokens` → `SupportedTokens`
- `GetMCPParameterName` → `MCPParameterName`
- `ParameterNameMapper`: `GetOriginalName` → `OriginalName`, `GetMCPName` → `MCPName`
- `Fusion`: `GetConfig` → `Config`, `GetHTTPClient` → `HTTPClient`, `GetCache` → `Cache`, `GetLogger` → `Logger`, `GetServiceNames` → `ServiceNames`, `GetService` → `Service`, `GetEndpoint` → `Endpoint`, `GetCircuitBreakerMetrics` → `CircuitBreakerMetrics`, `GetAllCircuitBreakerMetrics` → `AllCircuitBreakerMetrics`, `GetMetrics` → `Metrics`, `GetServiceMetrics` → `ServiceMetrics`, `GetGlobalMetrics` → `GlobalMetrics`, `GetCircuitBreakerSource` → `CircuitBreakerSource`
- `MultiTenantFusion`: `GetFusionForTenant` → `FusionForTenant`, `GetResource` → `ReadResource`, `GetPrompt` → `RenderPrompt`, `GetAuthManager` → `AuthManager`, `GetDatabaseCache` → `DatabaseCache`, `GetStats` → `Stats`
- `TokenStore`: `GetOAuthToken` → `LoadOAuthToken`, `GetCredentials` → `LoadCredentials` (interface and implementations)
- `CircuitBreaker`: `GetState` → `State`, `GetMetrics` → `Metrics`
- `AuthConfig.GetEffectiveTokenInvalidationConfig` → `EffectiveTokenInvalidationConfig`
- `ServiceConfig`: `GetEndpointByID` → `EndpointByID`, `GetEffectiveCircuitBreakerConfig` → `EffectiveCircuitBreakerConfig`
- `EndpointConfig`: `GetRequiredParameters` → `RequiredParameters`, `GetParameterByName` → `ParameterByName`, `GetEffectiveRetryConfig` → `EffectiveRetryConfig`
- `ParameterConfig.GetTransformedParameterName` → `TransformedParameterName`
- `Config`: `GetServiceByName` → `ServiceByName`, `GetAllEndpoints` → `AllEndpoints`, `GetRequiredEnvironmentVariables` → `RequiredEnvironmentVariables`
- `WithConfigManager` now takes `interface{ Config() *Config }`

**hub**
- `MCPClientManager.GetCachedTools` → `CachedTools`

**mcpserver**
- `MCPServer.GetMCPServer` → `Server`
- `ServiceProvider`: `GetAvailableServices` → `AvailableServices`, `GetService` → `Service`, `GetServiceAuthConfig` → `ServiceAuthConfig`

**metrics**
- `Collector`: `GetServiceStats` → `ServiceStats`, `GetAllServiceStats` → `AllServiceStats`, `GetUptime` → `Uptime`

**providers/health**
- `CircuitBreakerSource.GetAllCircuitBreakerMetrics` → `AllCircuitBreakerMetrics`
