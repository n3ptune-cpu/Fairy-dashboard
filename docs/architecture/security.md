# Security model

## Required deployment practices

- Keep agents on Tailscale. Never expose port `9101` directly to the public internet.
- Place the dashboard behind a correctly configured HTTPS reverse proxy when accessed remotely.
- Use a strong random `FAIRY_SESSION_SECRET`.
- Keep OIDC client secrets, Proxmox tokens, agent tokens and device credentials in the environment/secret files, not in YAML or Git.
- Use separate read and control tokens for every agent.
- Restrict panel access with OIDC groups and dashboard roles.
- Keep audit logs and protect the dashboard data directory.
- Install official signed releases and verify the release process before using self-update.

## Least privilege

- The dashboard service does not need local power or IPMI capabilities.
- On Windows, the agent normally runs as `NT SERVICE\fairy-agent`; a separate helper service handles selected elevated operations. The helper has no network access.
- The agent does not install a kernel driver or access other programs' memory.
- Optional controls are disabled by default and must be enabled locally on the agent.

## High-impact operations

Fan control, shutdown/reboot, Wake-on-LAN, plug socket switching, uninstall and self-update can affect physical systems. Enable only the capabilities required, understand their local safeguards, and test them on non-critical equipment first.

## Secrets handling

- Never commit tokens, passwords, private signing keys or real environment files.
- Use a dedicated, minimally privileged account for integrations such as Home Assistant.
- Treat Home Assistant long-lived tokens as powerful credentials; they are not read-only.
- Rotate tokens after suspected exposure or re-pairing events as required by the installation guide.

## Limitations

The project documentation states that the software is provided without warranty and has not undergone professional security testing. Operators are responsible for reviewing the code, configuration and network exposure before deployment.
