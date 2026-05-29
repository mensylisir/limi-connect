# Changelog

## [Unreleased]

### Added
- Production management API (`internal/mgmt`) with `/healthz`, `/readyz`, `/metrics`, `/debug/pprof`, sessions management
- CLI subcommands: `limictl send`, `limictl doctor`, `limictl version`, `limictl help`
- Config hot reload for `policy.yaml` and `patterns.yaml`
- Config validation (`Config.Validate`)
- Instance lock to prevent duplicate process startup (`syscall.Flock`)
- Panic recovery wrappers (`pkg/recover`) for all goroutines
- Structured logging (`log/slog`) replacing all `fmt.Printf` in internal packages
- `golangci.yml` linting configuration
- `CONTRIBUTING.md` developer guide
- Comprehensive unit tests for `config`, `orchestrator`, `app`, `transport`, `models`, `reloader`, `mgmt`
- Integration tests in `tests/integration/` for binary startup and CLI

### Fixed
- Command queue processing bug: `commandDone` left `busy=true`, causing queued commands to be re-queued instead of executed
- Short session ID panic: `s.ID[:8]` panicked when ID length was less than 8 characters
- `fmt.Printf` used for runtime logging in orchestrator and transport
- Management `/metrics` endpoint returned empty JSON `{}`
- Transport approval callback silently swallowed errors

### Security
- Log redaction for sensitive tokens (`password`, `token`, `secret`, `api_key`)
- Atomic file writes for heartbeat state persistence
- Nil-safe store access in orchestrator shutdown paths

## [0.1.0] - Initial Release

- 5-layer architecture: Transport → Application → Orchestrator → Runtime → Adapter
- PTY-based agent execution with ANSI support
- Session FSM: Idle → Running → WaitingApproval → Stopped → Interrupted
- Dual-layer interception: L1 command regex + L2 semantic output patterns
- Feishu WebSocket auto-reconnect with heartbeat
- SQLite WAL metadata store with local file stream logging (Lumberjack)
- Message deduplication (60s TTL) and token-bucket rate limiting (20rps)
