# System architecture

## Components

| Component | Runs where | Main responsibilities |
|---|---|---|
| Dashboard | Central homelab host | Web interface, login, roles, API, polling, audit log, state and administration |
| Agent | Each monitored Windows/Linux host | Collects host metrics and exposes a private HTTP API |
| External sources | Proxmox, UPSes, plugs, BMCs and Home Assistant | Supply virtualization, power, sensor and device data |
| Identity provider | Pocket ID / OIDC | Authenticates users and supplies identity/group claims |
| Network | Tailscale | Private connectivity between panel and agents |

## Data flow

1. A user signs in to the dashboard through the configured OIDC provider.
2. The dashboard polls Proxmox, configured power/UPS sources and registered agents.
3. Agents collect local metrics and return them over the Tailscale network.
4. The dashboard normalizes readings and presents hosts, processes, power, fans and history.
5. For a control action, the dashboard checks the user's role and confirmation requirements, then sends a request using the agent's separate control token.
6. The agent independently checks its local feature configuration and safety/approval rules before acting.

## Repository boundaries

- `Fairy-dashboard`: `cmd/fairy`, `internal/`, `deploy/` and the embedded web UI.
- `Fairy-agent`: `cmd/fairy-agent`, `internal/`, `pkg/`, `deploy/` and `AGENT.md`.
- Shared device code lives in the agent repository under `pkg/` and is imported by the dashboard as a Go module dependency.

## Network

- Agent default listener: its Tailscale address, TCP port `9101`.
- Dashboard default listener: `127.0.0.1:8080`.
- Agent traffic uses HTTP inside Tailscale; Tailscale provides transport encryption between devices.
- Do not publish agent port `9101` to the internet.
