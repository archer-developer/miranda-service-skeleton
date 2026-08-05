# miranda-service-skeleton

A template for Miranda MCP microservices — a small Go service that exposes
MCP tools over Streamable HTTP behind a bearer token. It's a working,
tested, lintable skeleton (not just a doc): `make check` passes as-is, and
`ping` is a runnable example tool showing the wiring pattern end to end.

Sibling projects [miranda](../miranda) (the "brain" — LLM orchestration, MCP
*client*) and [miranda_diary](../miranda_diary) (an MCP *server*, same shape
as this skeleton) establish the conventions this skeleton follows. See
`CLAUDE.md` for the full rationale and requirements.

```
Miranda <--Streamable HTTP (bearer token)--> httpserver
                                                  |
                                             mcpserver
                                            /   |   \
                                        tool  tool  tool
                                          |
                                  (your domain packages:
                                   a store, an API client, ...)
```

## Using this as a template for a new service

1. Copy this directory to the new service's location and remove `.git`
   history if any (or `git init` fresh).
2. Rename the module: `go.mod`'s module path, and every import of
   `github.com/archer-developer/miranda-service-skeleton` across the tree.
3. Rename `cmd/miranda-service` to `cmd/<your-service>` and update
   `Makefile` (`BINARY`, `CMD`), `main.go`'s doc comment, and
   `scripts/deploy.sh` (`remote_dir`, `service_name`, `binary_name`).
4. Pick a port that doesn't collide with sibling services and set it in
   `internal/config.Default()` (`HTTPAddr`) and `scripts/deploy.sh`
   (`healthz_port`).
5. Rename `SERVICE_MCP_TOKEN` (in `internal/config.Default()`,
   `.env.example`, `config/config.yaml.dist`) to a name specific to this
   service, e.g. `TASKS_MCP_TOKEN`.
6. Replace the `ping` tool in `internal/mcpserver/server.go` with real
   tools. Add domain packages under `internal/` as needed (a SQLite store,
   an API client, ...) and wire them into `mcpserver.New` from `cmd/.../main.go`.
7. Update `serverName`/`serverVersion` in `internal/mcpserver/server.go`.
8. Write this service's own `CLAUDE.md` — keep the shared "Conventions"
   section from this skeleton's `CLAUDE.md`, replace the "Architecture"
   section with this service's actual domain design (see `miranda_diary`'s
   `CLAUDE.md` for what a filled-in example looks like).
9. Run `make check` and fix anything that doesn't pass before the first
   commit.

## Building

Requires Go 1.25+. No Docker, no CGO.

```bash
go build -o miranda-service ./cmd/miranda-service
# or
make build
```

## Running

```bash
cp .env.example .env
# fill in SERVICE_MCP_TOKEN in .env (openssl rand -hex 32)

cp config/config.yaml.dist config/config.yaml
# edit config/config.yaml — only needs to override what differs from the
# documented defaults

make run
```

The server listens on `:8790` by default: `GET /healthz` (unauthenticated)
and `/mcp` (the MCP endpoint, requires `Authorization: Bearer <token>`).

Try the example tool once running:

```bash
curl -s http://localhost:8790/healthz
```

## Testing and quality

```bash
make test    # go test ./... -race
make lint    # golangci-lint run ./...
make fmt     # gofmt + goimports
make check   # fmt + lint + test — run this before every commit
```

`make tools` installs `golangci-lint` and `goimports` if they're not already
on `PATH`. There is no CI configured — `make check` is the enforcement
mechanism, so run it yourself before committing.

## Deploying

```bash
MIRANDA_DEPLOY_HOST=user@host ./scripts/deploy.sh
```

Cross-compiles for `linux/amd64`, ships the binary over SSH, and installs
it as a `systemd --user` service. `config/*.yaml` (everything except the
tracked `config.yaml.dist` template) and `.env` are **never uploaded** —
create them on the server by hand on first deploy.

## Configuration

Every field has a built-in default (`internal/config.Default()`), documented
with that default in `config/config.yaml.dist` (checked into git, never
loaded directly — copy it to `config/config.yaml`, or split it into several
`config/*.yaml` files, and only set what differs). Everything under
`config/*.yaml` except `config.yaml.dist` is gitignored, since real config
carries environment-specific details. See `internal/config`'s package doc
comment and `cmd/<service>/main.go`'s `configFilePaths` for exactly which
files get loaded and how they merge. Secrets are never stored in a config
file — only the *name* of the environment variable to read them from (e.g.
`auth_token_env: "SERVICE_MCP_TOKEN"`). The service refuses to start if a
required env var named in config is unset.

## Project layout

```
cmd/miranda-service/      entrypoint: config, wiring, HTTP listen, graceful shutdown
internal/config/          Default() + YAML config + validation
internal/envfile/         .env loader (real env always wins)
internal/mcpserver/       MCP tools (ping is a placeholder — replace it)
internal/httpserver/      bearer-token auth + /healthz
scripts/deploy.sh         cross-compile + SSH deploy + systemd --user restart
```

See `CLAUDE.md` for the full set of architecture, testing, and code-quality
requirements every service built from this skeleton is expected to follow.
