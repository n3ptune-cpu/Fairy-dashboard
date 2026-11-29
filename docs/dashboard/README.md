# Fairy Dashboard

The dashboard is the central web application for monitoring a homelab. It combines Proxmox clusters, agent-monitored hosts, power meters, plugs and UPS data in one interface.

## Features

- Host and Proxmox overview
- CPU, memory, storage, network, GPU and process monitoring (where supported)
- Power-source and UPS readings, totals and history
- Fan status and optional fan control
- Host power actions and Wake-on-LAN when explicitly enabled
- OIDC sign-in, user roles, site visibility and administrative tools
- Audit logging, health checks and signed release updates

## Requirements

- Go `1.27.4` or newer to build the current source.
- A supported Linux host for the panel service.
- Pocket ID or another compatible OIDC provider configured for the panel.
- Tailscale connectivity to monitored agents.
- Configuration and environment files under `/etc/fairy/` for the standard deployment.

## Build

```sh
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$(git describe --always)" -o fairy ./cmd/fairy
go test ./...
go vet ./...
```

## Run

```sh
fairy serve \
  --config /etc/fairy/config.yaml \
  --env-file /etc/fairy/fairy.env \
  --listen 127.0.0.1:8080
```

Demo mode uses simulated data and has no login. It is restricted to loopback addresses:

```sh
fairy serve --demo
```

## Configuration files

| File | Purpose |
|---|---|
| `/etc/fairy/config.yaml` | Non-secret settings: listener, OIDC, Proxmox, agents, polling, audit and data paths |
| `/etc/fairy/fairy.env` | Secrets and environment variables referenced by name from YAML |
| `deploy/config.example.yaml` | Annotated configuration template |
| `deploy/fairy.env.example` | Environment template |
| `deploy/fairy.service` | Hardened systemd service unit |

Generate a session secret:

```sh
openssl rand -base64 48
```

Set it as `FAIRY_SESSION_SECRET` in `fairy.env`. Do not use the example value. Keep comments on separate lines in the environment file; do not append comments to values.

## Add an existing agent manually

1. Copy the agent's read token into the panel environment file.
2. If controls are enabled, copy its separate control token into the environment file.
3. Add an entry under `agents:` in `config.yaml`.
4. Set the agent's Tailscale URL, normally `http://<tailscale-ip>:9101`.
5. Reference the environment variable names with `token_env` and `control_token_env`.
6. Restart the dashboard service.

Example:

```yaml
agents:
  - id: workstation
    name: Workstation
    url: http://100.64.0.21:9101
    token_env: AGENT_TOKEN_WORKSTATION
    group: Home
    site: Home
```

For the preferred guided flow, use **Add host** in the dashboard. It generates a one-time pairing command; follow the current `Fairy-agent/AGENT.md` instructions.

## Useful commands

```sh
fairy admin help
fairy admin config check
fairy admin users list
fairy version
fairy update --check
```

Use `fairy admin help` for the complete command list supported by the installed version.

## API documentation

The dashboard can expose `/docs` and `/api/openapi.json` when `enable_docs: true` is set in `config.yaml`. Access requires sign-in and an appropriate role. Keep this disabled unless the API documentation is needed.

## Deployment and updates

Use the supplied systemd unit and example deployment files. The panel's update command checks signed releases and can install the update, restart the service and roll back if the health check fails. Read the repository's upgrade notes before updating an existing installation.

## Related references

- [Dashboard repository](https://github.com/n3ptune-cpu/Fairy-dashboard)
- [Example dashboard configuration](https://github.com/n3ptune-cpu/Fairy-dashboard/blob/main/deploy/config.example.yaml)
- [Agent setup guide](https://github.com/n3ptune-cpu/Fairy-agent/blob/main/AGENT.md)
