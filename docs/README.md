# Fairy Documentation

Concise documentation for the Fairy homelab monitoring platform.

## Projects

| Component | Responsibility | Repository |
|---|---|---|
| Fairy Dashboard (`fairy`) | Web UI, API, authentication, polling, administration, Proxmox and power overview | [Fairy-dashboard](https://github.com/n3ptune-cpu/Fairy-dashboard) |
| Fairy Agent (`fairy-agent`) | Per-host metrics collection and explicitly enabled host controls | [Fairy-agent](https://github.com/n3ptune-cpu/Fairy-agent) |

The agent repository also contains shared Go packages used by the dashboard for device and power integrations.

## Documentation map

- [System architecture](architecture/overview.md)
- [Dashboard guide](dashboard/README.md)
- [Agent guide](agent/README.md)
- [Dashboard–agent integration](architecture/agent-contract.md)
- [Security model](architecture/security.md)
- [Development guide](development/README.md)

## Important safety notes

- Use Tailscale for dashboard-to-agent connectivity. Do not expose agent port `9101` directly to the public internet.
- The agent is read-only by default. Power, fan, Wake-on-LAN, self-update, uninstall and socket-switching features require explicit configuration.
- Keep read and control tokens separate. Store secrets in environment/secret files, not YAML configuration.
- This project is provided under the MIT license and is used at your own risk. Review the security guidance before enabling controls.

## Source of truth

These documents summarize the public repository documentation and example configuration. For version-specific details, always compare against the checked-out release's `README.md`, `AGENT.md`, `deploy/*.example.yaml` and release notes. Configuration keys and feature availability can change between versions.
