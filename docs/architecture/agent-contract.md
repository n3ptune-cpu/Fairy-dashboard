# Dashboard–agent contract

## Connection

- The dashboard connects to each agent at its configured URL, normally `http://<tailscale-address>:9101`.
- Requests use `Authorization: Bearer <token>`.
- Monitoring uses the read token.
- Control requests use a separate control token.

## Core endpoints

| Method | Endpoint | Purpose |
|---|---|---|
| `GET` | `/metrics` | CPU, memory, disks, network, GPU, sensors and optional battery/device/helper data |
| `GET` | `/processes?limit=&sort=` | Process information |
| `GET` | `/fan/status` | Fan state and supported modes |
| `POST` | `/fan/mode` | Change fan mode |
| `POST` | `/fan/duty` | Set fan duty |
| `POST` | `/power` | Request supported power action |
| `POST` | `/wol` | Wake a configured MAC address |

The exact schema and additional endpoints are versioned with Fairy-agent. The dashboard repository includes an agent contract test that exercises the real dashboard poller/API against the agent handler.

## Control request rules

1. The dashboard checks the signed-in user's permissions and applicable confirmation/step-up requirements.
2. The dashboard sends the request with the control token.
3. The agent checks its own configuration, rate limits and machine-side safety/approval rules.
4. The agent either performs the action or returns a refusal/error.
5. The dashboard records and displays the result.

A dashboard setting alone cannot enable a feature that remains disabled in the agent's local configuration.
