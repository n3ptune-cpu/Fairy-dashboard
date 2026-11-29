# Development guide

## Prerequisites

- Go `1.27.4` or newer for the current source.
- Git.
- Access to both repositories when changing shared packages or the dashboard-agent contract.

## Build and test

Dashboard:

```sh
go test ./...
go vet ./...
CGO_ENABLED=0 go build ./cmd/fairy
```

Agent:

```sh
go test ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build ./cmd/fairy-agent
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build ./cmd/fairy-agent
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./cmd/fairy-agent
```

Run platform-specific tests on the target operating system where possible. Some Windows tests require services, elevated permissions or hardware and may report that they were skipped.

## Shared package workflow

The dashboard imports shared packages from the Fairy-agent Go module.

1. Make and test the shared-package change in Fairy-agent.
2. Commit the change and create a new immutable Go module tag (`vX.Y.Z`).
3. Push the commit and tag.
4. In Fairy-dashboard, update the dependency:

```sh
go get github.com/n3ptune-cpu/Fairy-agent@vX.Y.Z
go mod tidy
```

5. Run dashboard tests and the agent contract tests.

Never move or recreate a published module tag. Go's checksum database records the contents associated with a version.

## Release notes

The repositories use GitHub Actions for CI and release builds. Fairy-agent release builds include platform binaries, checksums and signed release metadata. The dashboard update flow verifies signed releases. Follow each repository's current release setup documentation; never put private signing keys in the repository.

## Code map

| Repository path | Responsibility |
|---|---|
| Dashboard `cmd/fairy` | Panel executable and CLI |
| Dashboard `internal/` | Web/API, polling, state, auth and contract tests |
| Dashboard `deploy/` | Example configuration and service/deployment assets |
| Agent `cmd/fairy-agent` | Agent executable and administration commands |
| Agent `pkg/agent` | Agent HTTP server, collection and control implementation |
| Agent `pkg/devices`, `pkg/power`, `pkg/ups` | Shared device, power-source and UPS integrations |
| Agent `pkg/approval` | Machine-side approval checks |
| Agent `pkg/helper` | Windows elevated helper service |
| Agent `deploy/` | Installers, systemd units and example configuration |
