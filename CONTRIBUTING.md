# Contributing to Limi Connect

Thank you for your interest in contributing to Limi Connect!

## Development Setup

1. **Prerequisites**
   - Go 1.25+
   - SQLite3 development libraries (`libsqlite3-dev` on Debian/Ubuntu)
   - Docker & Docker Compose (optional, for containerized development)

2. **Clone and build**
   ```bash
   git clone <repo-url>
   cd limi-connect
   go build ./cmd/limictl
   ```

3. **Run tests**
   ```bash
   go test -race ./...
   ```

## Code Style

- Follow standard Go conventions (`gofmt`, `go vet`)
- Use structured logging (`log/slog`) for all runtime logs
- Never use `fmt.Printf` / `fmt.Println` in internal packages
- Wrap errors with context: `fmt.Errorf("context: %w", err)`
- Panic recovery is required for every spawned goroutine (use `pkg/recover`)
- All new features must include unit tests

## Architecture

Limi Connect uses a 5-layer architecture:

```
Transport (L1) → Application (L2) → Orchestrator (L3) → Runtime (L4) → Adapter (L5)
```

- **Transport**: Platform adapters (Feishu WebSocket / HTTP callback)
- **Application**: Command parsing and user-facing logic
- **Orchestrator**: Session lifecycle, command queue, approval workflow
- **Runtime**: PTY process management
- **Adapter**: Agent-specific exec config and pattern matching

## Testing

- All new features require tests
- All bug fixes should include a regression test
- Tests must pass with the race detector: `go test -race ./...`

## Commit Messages

- Use present tense ("Add feature" not "Added feature")
- Use imperative mood ("Move cursor to..." not "Moves cursor to...")
- Keep the first line under 72 characters

## Questions?

Open an issue or discussion on the repository.
