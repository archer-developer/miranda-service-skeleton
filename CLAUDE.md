# miranda-service-skeleton — project notes for Claude Code

This is a **template**, not a deployed service: the base skeleton for every
future Miranda MCP microservice. It's a sibling to
[miranda](../miranda) (the "brain" — LLM orchestration, MCP *client*) and
[miranda_diary](../miranda_diary) (an MCP *server*, the closest existing
example of what a service built from this skeleton looks like once filled
in). The requirements below are distilled from what those two services
already do consistently — treat them as binding for any new service unless
there's a documented, specific reason to deviate.

The skeleton is runnable as-is: `make check` passes, and `ping` in
`internal/mcpserver/server.go` is a working example tool. When starting a
new service, follow the bootstrap checklist in `README.md` first, then
delete this paragraph and the `ping` tool.

## Conventions

- **Write explanatory comments** — doc-comments on exported symbols,
  comments on non-obvious logic and on *why* a decision was made. This
  family of projects intentionally diverges from a terse/no-comments
  default: these are small home-infra services maintained intermittently,
  and future-you (or Claude, months later) benefits more from carried-forward
  reasoning than from terse code.
- **No Docker, no CGO.** Single static Go binary (`CGO_ENABLED=0`). If a
  service needs a database, use `modernc.org/sqlite` (pure-Go) — never
  `mattn/go-sqlite3` or anything else requiring cgo. The binary runs
  host-native under `systemd --user`, not in a container.
- **Config**: every field has a Go-level default in `internal/config.Default()`.
  `config/config.yaml.dist` is the single, checked-into-git source of truth
  documenting every available field and its default — it is never loaded by
  the running service. A real deployment provides any number of
  `config/*.yaml` files (a single `config.yaml`, or split by topic), each
  gitignored (only `config.yaml.dist` is tracked). `main.go`'s
  `configFilePaths` lists them (`os.ReadDir`, not `filepath.Glob` — a
  directory that's missing, unreadable, or named with glob metacharacters
  must be handled explicitly and loudly, not silently swallowed as "no
  matches") and passes the resulting paths, in that order, to
  `config.Load(paths...)`, which starts from `Default()` and unmarshals each
  file on top of it in turn — a deliberate partial-merge trick via
  `yaml.Unmarshal` into an already-populated struct, applied once per file,
  so unset keys keep their default and a later file overrides only the
  fields it actually sets. A missing file is not an error. Call a
  `validate()` method at the end of `Load()` to reject values `Default()`
  would never produce but a hand-edited file could (empty required strings,
  a max below a min, an unrecognized enum value, ...).
- **Secrets are never in YAML.** Config stores only the *name* of an
  environment variable (`auth_token_env`, `api_key_env`, ...); the actual
  value is read from the process environment at startup via `os.Getenv`.
  The service refuses to start (fatal, logged, `os.Exit(1)`) if a required
  one is empty. This lets config be committed to git safely and audited
  without ever containing a secret.
- **`.env` is dev-only convenience, real env always wins.** `internal/envfile.Load`
  sets a variable only if it isn't already set in the process environment —
  never overwrite. This means the exact same binary invocation works
  unchanged whether secrets come from a checked-out `.env` (local dev) or a
  real environment (`systemd`'s `EnvironmentFile=`, a process supervisor).
  A missing `.env` file is not an error, just a `Warn` log line.
- **Error wrapping**: `fmt.Errorf("<package/function>: <what>: %w", err)`
  everywhere — the package or function name as the message prefix makes
  wrapped error chains readable without needing to look at a stack trace.
- **No DI framework, no HTTP router/middleware library.** Plain `net/http`
  with `http.ServeMux`'s method-and-path patterns (`"GET /healthz"`).
  Dependencies are wired manually, top-down, in one `run()` function in
  `main.go` — construct stores/clients, pass them (or narrow interfaces over
  them) into the next layer's constructor. No container, no reflection-based
  wiring.
- **Module path convention**: `github.com/archer-developer/<service-name>`.
  Binary and `cmd/` directory are named after the service
  (`cmd/miranda-diary`, not `cmd/server` or `cmd/main`).
- **No Docker, no CI.** Every sibling service is deployed by hand-rolled
  `scripts/deploy.sh` over SSH to a single host as a `systemd --user`
  service — no `Dockerfile`, no `.github/workflows`. `make check` run
  locally before committing is the actual quality gate. Don't add CI
  config or a Dockerfile to a new service without discussing it first —
  it's a deliberate scope decision made across the whole family, not an
  oversight.

## Architecture

```
Miranda <--Streamable HTTP (bearer token)--> httpserver
                                                  |
                                             mcpserver
                                            /   |   \
                                        tool  tool  tool
                                          |
                                 (domain packages: a store,
                                  an external API client, ...)
```

- **`cmd/<service>/main.go`** — the only place wiring happens. Order:
  bootstrap `slog` logger for pre-config errors → `envfile.Load(".env")` →
  `config.Load(path)` → build the real logger from `cfg.Logging` → check
  required env vars are set (fatal if not) → construct domain
  packages/stores/clients → `mcpserver.New(...)` → wrap in
  `mcp.NewStreamableHTTPHandler` → `httpserver.New(handler, token)` →
  `signal.NotifyContext(os.Interrupt, syscall.SIGTERM)` → serve until
  cancelled → `httpServer.Shutdown` with a 10s timeout.
- **`internal/config`** — see Conventions above. Add fields as the service
  grows; every new field needs a default and, if an empty/zero value would
  be unsafe, a `validate()` check.
- **`internal/envfile`** — copy as-is; it has no domain coupling.
- **`internal/mcpserver`** — uses the official
  `github.com/modelcontextprotocol/go-sdk/mcp`. Each tool: a typed
  `XxxInput`/`XxxOutput` struct pair with `json` + `jsonschema:"..."` tags
  (the schema is generated from the struct, so the description you write in
  the tag is what the calling model sees), a handler with signature
  `func(ctx, *mcp.CallToolRequest, In) (*mcp.CallToolResult, Out, error)`
  registered via `mcp.AddTool(server, &mcp.Tool{Name, Description}, handler)`.
  Validate required fields up front with `strings.TrimSpace(x) == ""`
  checks and return a plain `fmt.Errorf` — the SDK surfaces it to the
  caller as a tool error. Return both a human-readable `mcp.TextContent`
  summary *and* the structured `Out` value from every handler; callers may
  use either.
- **`internal/httpserver`** — a two-route `http.ServeMux`: unauthenticated
  `GET /healthz` (used by `deploy.sh`'s post-restart smoke test) and `/mcp`
  behind `requireBearerToken`. Keep this package free of MCP-specific
  knowledge — it only knows it's wrapping "some handler" behind a bearer
  check, so `mcpHandler` stays swappable.
- **Storage, if the service needs it**: one SQLite file per subsystem
  (`data/<subsystem>.db`), pure-Go driver, typed store methods
  (`Add`, `Get`, `Search`, `Remove`, ...) — never leak `*sql.DB` or raw
  query strings past the store's own package. See `miranda_diary`'s
  `internal/diary` for a worked example (including binary-BLOB embedding
  storage and in-memory cosine similarity — don't reach for a vector
  database until profiling shows the in-memory approach is actually the
  bottleneck).

### Multi-tenant / multi-user services

If a service's data belongs to different users of Miranda (not just a
single household), every record must carry an explicit `user_id`, every
tool call must accept `user_id` as a parameter (not derive it from the
bearer token — there is one shared token because Miranda is the only
caller, and Miranda already knows who it's talking to from conversation
context), and every query must filter by it. A delete/update with the wrong
`user_id` must fail silently (e.g. `{"deleted": false}`), not with an error
that reveals whether the record exists under a different owner. Ship a test
named `Test*_UserIsolation` (see Testing below) — this is not optional for
a multi-tenant store.

## Security requirements

- Bearer token auth on every non-health endpoint, compared with
  `crypto/subtle.ConstantTimeCompare` — never `==` on secrets.
- An empty/unconfigured token must **fail closed** (500, "server
  misconfigured"), not accept arbitrary requests.
- `/healthz` is the only endpoint allowed to be unauthenticated, and it
  must not leak anything beyond liveness (no version strings, stack traces,
  or config values).
- Never log secret values (tokens, API keys) — logging the *name* of the
  env var they come from is fine and often useful for debugging startup
  failures.
- See "Multi-tenant / multi-user services" above for isolation
  requirements when applicable.

## Testing

```bash
make test    # go test ./... -race
```

- Use `testify` (`assert` for non-fatal checks, `require` for fatal
  preconditions like setup errors) — no other assertion or mocking
  framework.
- Prefer one short, descriptively-named `Test*` function per scenario over
  a single sprawling table, unless the cases are truly a flat enumeration
  of input→output pairs (e.g. `validate()` rejecting each bad field) — then
  a table is clearer.
- Test helpers that build fixtures should call `t.Helper()` and register
  cleanup with `t.Cleanup(...)`, not bare `defer`, so cleanup still runs if
  the helper itself fails a `require`.
- Prefer small, narrow interfaces (like `miranda_diary`'s `Embedder`) over a
  mocking framework — a hand-written fake implementing a two-method
  interface is simpler than generated mocks and keeps the interface honest
  (if it's annoying to fake, it's probably too wide).
- In-memory backends for tests where available (`sqlite.Open(":memory:")`)
  — fast, no filesystem setup, no cleanup risk.
- Every multi-tenant store ships a `Test*_UserIsolation` test as described
  above; treat it as the single most important test in that package.
- No CI is configured for this family of services — `make check` (which
  includes `test`) run locally before every commit is the actual gate.
  Don't skip it because "it's just a small change."
- Add an integration test (a black-box test wiring together fakes and real
  storage, see `miranda`'s `test/integration`) once a service's tool
  handlers start composing multiple domain packages — a single MCP
  microservice with 1-3 simple tools usually doesn't need one; unit tests
  against in-memory backends are sufficient at that scale.

## Code quality and static analysis

```bash
make fmt     # gofmt + goimports
make lint    # golangci-lint run ./...
make check   # fmt + lint + test — run before every commit
```

- `.golangci.yml` uses the v2 schema with a deliberately minimal linter set
  (`errcheck`, `govet`, `ineffassign`, `staticcheck`, `unused`) — resist the
  urge to pile on `gofumpt`/`revive`/`gocritic` by default. If you add a
  linter or an exclusion, add a comment explaining why, the same way the
  existing `errcheck` exclusion for `Close`/`Write` explains itself.
- `make tools` installs `golangci-lint` and `goimports` if missing.
- Run `make check` (not just `go build`) before considering any change
  done — a change that builds but fails `go vet`/`staticcheck` or isn't
  `gofmt`-clean is not finished.

## Deploying

```bash
MIRANDA_DEPLOY_HOST=user@host ./scripts/deploy.sh
```

- Cross-compiles `GOOS=linux GOARCH=amd64 CGO_ENABLED=0`, ships the binary
  and a generated `systemd --user` unit over `scp`/`ssh`, restarts the
  service, then polls `/healthz` a few times as a smoke test before
  declaring success.
- `config/*.yaml` (everything except the tracked `config.yaml.dist`
  template) and `.env` are **never touched by deploy** — they live on the
  target host and hold real, environment-specific values. Create them by
  hand on first deploy (copy `config.yaml.dist` to `config/config.yaml` and
  edit); the service's own startup check (empty required env var → fatal) is
  the safety net if `.env` is forgotten.
- The deploy host is passed via `MIRANDA_DEPLOY_HOST`, not hardcoded, so a
  copy-pasted `deploy.sh` can't silently deploy to the wrong machine.

## What's deliberately not here

Keep this section in every service's own `CLAUDE.md`, updated with that
service's specific scope decisions — it documents choices, not gaps:

- **Docker / containers** — host-native `systemd --user` binaries are
  simpler to operate for a single-host home-infra deployment.
- **CI/CD pipeline** — `make check` run locally is the gate; there's no
  remote build/test infrastructure for this family of services.
- **An HTTP framework or router library** — `net/http` + `ServeMux`'s
  method-and-path routing is sufficient for the handful of routes
  (`/healthz`, `/mcp`) these services expose.
- **A DI container** — manual constructor wiring in `main.go` stays
  readable at this scale; revisit only if a service's `run()` function
  becomes genuinely hard to follow.
- **A mocking framework** — narrow hand-written interfaces plus small fakes
  cover it.
- **A vector database** — in-memory similarity search over SQLite is
  sufficient until profiling proves otherwise (see `miranda_diary`).

## When writing this service's own CLAUDE.md

Follow the shape both sibling services use: one-line role statement →
**Conventions** (copy this skeleton's Conventions section, since it's
shared) → **Architecture** (replace the generic diagram above with this
service's actual domain design, with a request-flow walkthrough for the
non-obvious tool) → **Testing** → **Deploying** → **What's deliberately not
here** (update with this service's own scope decisions, not just the
inherited ones above).
