# AGENTS.md

## Cursor Cloud specific instructions

### Overview

etcd is a distributed reliable key-value store written in Go. It is a multi-module monorepo managed via `go.work`. No external services (databases, caches, etc.) are required — etcd is entirely self-contained.

### Prerequisites

- **Go 1.26+** (check `go.mod` for the minimum version)
- `$HOME/go/bin` must be on `PATH` (golangci-lint and other Go-installed tools are placed there)

### Key commands

| Task | Command |
|------|---------|
| Build all binaries | `make build` |
| Run lint | `make verify-lint` |
| Run unit tests | `make test-unit` |
| Run integration tests | `make test-integration` |
| Run e2e tests | `make test-e2e` (builds first) |
| Run all static checks | `make verify` |
| Auto-fix lint/format | `make fix` |

See `Makefile` and `CONTRIBUTING.md` for the full list.

### Running etcd locally

```bash
./bin/etcd --data-dir /tmp/etcd-data
```

Default ports: **2379** (client API), **2380** (peer). Use `./bin/etcdctl` to interact:

```bash
./bin/etcdctl put key value
./bin/etcdctl get key
```

### Gotchas

- `make verify-lint` auto-installs `golangci-lint` to `$HOME/go/bin/`. If lint fails with "command not found", ensure `$HOME/go/bin` is on `PATH`.
- The full `make test-unit` suite can take several minutes. For quick iteration, test individual packages: `go test ./server/etcdserver/... -count=1`.
- E2E tests (`make test-e2e`) require binaries to be built first (the Makefile target handles this via the `build` prerequisite).
- The `go.work` workspace file is auto-generated. Use `make update-go-workspace` if modules change, and `make verify-go-workspace` to validate it.
