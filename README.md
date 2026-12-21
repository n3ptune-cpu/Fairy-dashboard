# Fairy-dashboard

> [!WARNING]
> Heads up: this whole thing was written by AI. We're not programmers,
> so we can't help you set it up or fix your install. If you want a
> feature or found a bug, open an issue and we'll have the AI look at it.
> It might not work on your hardware.
>
> It's MIT, so no warranty, use it at your own risk. Nobody has
> professionally security-tested it. It can shut down and reboot PCs
> and change fan speeds if you turn those on, and on Windows part of
> it runs as SYSTEM. Only connect to the agents over Tailscale, never
> straight from the internet, and only install from our Releases page.

The Fairy panel: a homelab panel for Proxmox clusters, agent-monitored hosts, wall power (Shelly, Tasmota, NUT, Redfish) and UPSes, behind Pocket ID. Go rewrite of the Python prototype with the same JSON API; the web UI is
embedded in the binary.

> Status: the `fairy` panel is complete (feature parity with the prototype). `fairy-agent`, the metrics agent
> for the machines it watches (Windows and Linux), lives in its own repository,
> [github.com/n3ptune-cpu/Fairy-agent](https://github.com/n3ptune-cpu/Fairy-agent), together with the device code
> both programs share (plugs, UPSes, BMCs). The panel imports that code from there instead of keeping a
> copy, and `internal/agentcontract` runs the panel's real poller and web API against the real agent handler.

Two repositories:

| Repository | What is in it |
| --- | --- |
| [Fairy-dashboard](https://github.com/n3ptune-cpu/Fairy-dashboard) (this one) | the `fairy` panel: web UI, API, poller, login, admin CLI, panel deployment files |
| [Fairy-agent](https://github.com/n3ptune-cpu/Fairy-agent) | `fairy-agent`, its install files and [AGENT.md](https://github.com/n3ptune-cpu/Fairy-agent/blob/main/AGENT.md), plus the shared Go packages under `pkg/` |

## Build

```sh
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$(git describe --always)" -o fairy ./cmd/fairy
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o fairy-linux-arm64 ./cmd/fairy
go test ./... && go vet ./...
```

Static binary, no runtime dependencies besides `/etc/fairy/config.yaml` and `/etc/fairy/fairy.env`.

The build needs Go 1.27.4 or newer. `go build` downloads the shared packages from
`github.com/n3ptune-cpu/Fairy-agent` (the version pinned in `go.mod`, checked against `go.sum`) like any other
dependency. To change shared code, change it in Fairy-agent, tag a new version there, then here run
`go get github.com/n3ptune-cpu/Fairy-agent@vX.Y.Z && go mod tidy`. The agent itself is built in its own
repository (see its README).

`go.mod` also has the line `godebug multipathtcp=0`: the panel does not use Multipath TCP, which Go otherwise
switches on for listeners on Linux. `go version -m fairy` shows `DefaultGODEBUG=multipathtcp=0`. Fairy-agent's
`go.mod` has the same line for the agent's programs; neither reaches the other's.

## Run

```sh
fairy serve [--config /etc/fairy/config.yaml] [--env-file /etc/fairy/fairy.env] [--listen 127.0.0.1:8080]
                              # listen: --listen, else $FAIRY_LISTEN, else `listen:` in config.yaml, else
                              # 127.0.0.1:8080. The env file is read first, so FAIRY_* settings in it count.
fairy serve --demo            # simulated data, NO login, refuses anything but 127.0.0.1 / ::1 / localhost (port 8090)
fairy serve --demo --demo-as viewer:Bob   # ...as a viewer of the Bob site sees it (or: pending, admin);
                              # the demo menu (top right) has a "Preview as" switcher too
fairy admin help              # break-glass CLI: users and sites, tokens, sessions, control kill switch, host
                              # power flags, polling, audit tail, config check, health (all audited as "cli")
fairy admin users set-role you@example.com admin   # locked out? make yourself admin again. It shows the account
                              # it found and asks before making an admin: answer yes, or add --yes (needed
                              # when there is no terminal: a script, cron, ssh without -t). An address that
                              # `fairy admin users list` marks "(unverified)" does not find an account: use the
                              # SUBJECT from that list instead: fairy admin users set-role <subject> admin --yes
fairy update --check          # installed vs the latest signed Fairy-dashboard release
fairy update [--yes]          # as root on the panel host: install it, restart fairy.service, roll back on failure
fairy version
```

See `deploy/config.example.yaml`, `deploy/fairy.env.example` and `deploy/fairy.service` (hardened systemd unit,
no capabilities needed: the panel never runs local power or IPMI commands).

`FAIRY_SESSION_SECRET` in `fairy.env` signs the session cookies. Make it with `openssl rand -base64 48`. The
panel does not start with the example value from `deploy/fairy.env.example` or with one character repeated.
In `fairy.env` nothing may follow a value: `FAIRY_INSECURE_COOKIES=1   # testing` is read, comment and all,
as one value (by systemd and by Fairy), and the setting is then off. Comments go on lines of their own. The
panel's log at start and `fairy admin config check` name a variable that looks like this.

**Trying changes on your own PC, without Pocket ID?** That is a separate *test build*
(`go build -tags fairytest`), see [TESTING-LOCAL.md](TESTING-LOCAL.md). It has no sign-in, so it only runs on
`127.0.0.1` with its own empty state, and no release contains it.

**Updating a panel that already runs?** Read [Upgrading to this release](#upgrading-to-this-release) first.
It is short, and it names what to look at in `config.yaml`: the one file build 13 started with that this
release refuses (two `systems:` entries with one id) and the new keys (write them only after the update).

### Agents

Each watched machine runs `fairy-agent` (Windows service or systemd unit), reachable only over Tailscale on port
9101. It is built and documented in [Fairy-agent](https://github.com/n3ptune-cpu/Fairy-agent):
[AGENT.md](https://github.com/n3ptune-cpu/Fairy-agent/blob/main/AGENT.md) explains installing it on Windows
(PowerShell, `deploy/install-fairy-agent.ps1` in that repository) and Linux (`deploy/fairy-agent.service`), its
settings (`deploy/fairy-agent.config.example.yaml`), how to add it to the panel's `agents:`, and what it never touches on a gaming PC (no driver, no access to other programs'
memory). The contract, in short: `GET /metrics`, `GET /processes?limit=&sort=`, `GET /fan/status` with the read
token, `POST /fan/mode`, `/fan/duty`, `/power`, `/wol` with the separate control token, both as
`Authorization: Bearer`; every POST feature is off on the agent until its owner enables it.

Laptops: newer agents add an optional `battery` object to `/metrics` (`percent`, `state` charging / discharging /
full / idle, `ac_online`, `power_w` positive while discharging, `time_remaining_s`, `health_pct`). The panel
shows it as a Battery box on the host page and the charge in the host list; agents without it keep working.

**Model name.** The Overview shows a host's model under its name when its agent reports one. An admin can set
a name of their own instead: the host's page, the ⋯ menu, **Set model name**; **Clear** brings the reported
model back. The reported model stays one step behind the name (its tooltip on the Overview, the ⓘ on the
host's page). The name is kept by the panel (`state.json`, `host_models`), is 1 to 64 characters on one line,
and goes when the host is removed. Admins only, from a browser session, no "Confirm it's you"; audited as
`host.model`. API: `PUT /api/systems/{id}/custom-model`.

**Elevated helper** (Fairy-agent v0.5.0+, Windows): the agent runs as `NT SERVICE\fairy-agent` and a separate
LocalSystem service without network access, `fairy-agent-helper`, reads Core Temp and the BMC's sensors, drives
the fans (with the agent's temperature watchdog), runs power actions and installs updates. `/metrics` then carries a
`helper` block (state, needed, version, since, watchdog, features, error) and, while it is not running, an
`unavailable` list of what it would read (`power_control.available` false when it does the power actions). The host page shows
"Elevated helper: running / stopped / error" next to the name (only on hosts that need it), with Stop / Start in its
menu: admins only, typed host name, step-up sign-in, rate limit, audited as `helper_stop` / `helper_start`
(`POST /api/systems/{id}/helper/stop|start`, sent to the agent's `/helper/stop|start` with its control token). While it
is stopped the readings it provides collapse into one "paused" line with a Start button, the Fans tab's controls are
disabled (the panel also refuses fan writes), shut down / reboot / sleep say "start the helper first", and the host list
flags the host. Linux and older agents send no helper.

**Sleep** (Fairy-agent v0.4.2+): the Power menu of a host whose agent has power control and reports
`power_control.sleep: true` offers Sleep next to Shut down / Reboot, with the same typed name, step-up sign-in,
audit, delay and Cancel. If the agent says the machine cannot sleep (e.g. a Modern-Standby-only laptop) the menu
shows why; older agents show "needs v0.4.2". Proxmox nodes are not offered Sleep. While it sleeps the host shows
"asleep (from panel)" (and an informational notification, not an alarm) until it is seen again; Power on
(Wake-on-LAN) wakes it, which from sleep needs the network card's "Allow this device to wake the computer" /
"Wake on Magic Packet".

**Uninstall agent** (Fairy-agent 0.11.0+): the host's menu offers it only to admins, and only when the agent
says it may (`uninstall.enabled: true` in that machine's own `config.yaml`, which nothing from the panel can
switch on). You type the host's name, then Pocket ID asks for your passkey, and the machine checks that approval
itself: it is for "uninstall" on exactly that machine, used once, and **a machine without the passkey check
refuses it** (set the check up first, see [The check on the machine itself](#the-check-on-the-machine-itself)).
The panel refuses before any sign-in when it knows the machine has no check, and it never sends the request
without an approval, also when a machine answers that none is needed. Browser session only (API tokens get
403), CSRF header, the kill switch, the control rate limit; audited as `agent_uninstall`
(`POST /api/systems/{id}/uninstall`, sent to the agent's `/uninstall` with its control token and the approval).
The agent answers `202 uninstalling` and the machine goes offline within a minute: Windows removes the agent,
helper and updater services (the helper checks the approval there; Fairy-agent's AGENT.md, "Uninstall from the
panel"), Linux a fixed root unit runs the removal script. **What stays:** the machine's config, tokens and logs,
and the host in this panel's list until you press **Remove from the panel** on its page.

**Power on via BMC** (Fairy-agent v0.4.2 `bmc_relay`): for a machine Wake-on-LAN cannot wake (e.g. its BMC
shares the LAN port), `systems: [{id: agent-1, bmc_power: {relay: agent-2, target: server-bmc}}]`
(or "Or powered on via BMC by" in Add host) names an always-on agent that can reach the BMC and its
`bmc_relay` target (see AGENT.md for the agent side: `fairy-agent bmc-relay add`, `fairy-agent secret set`). The
relay agent's entry needs `control_token_env`. While the machine is offline and the relay is online and reports
the target, the host page and Power menu offer "Power on (via BMC, through AGENT-2)", with typed name,
step-up sign-in and audit like the other power actions; if the relay cannot reach the BMC (laptop not cabled)
the error says so. (`agent-1`, `agent-2` and `server-bmc` are example names.) Radeon cards on Windows whose
agent reads AMD's ADL (v0.4.2) show their temperature and watts "via AMD".

**What a newer agent refuses, and what the panel shows then** (Fairy-agent 0.6.0). The agent's side of each
point is in AGENT.md. Its Windows parts are listed there under "Not yet tested on a real Windows PC".

* **Fans.** The agent answers a fan speed below 100 % with HTTP 409 and a sentence when it is not safe. The
  panel shows that sentence as it is. The answer also carries one of three codes:

  | Code | When |
  | --- | --- |
  | `fan_too_hot` | the processor is at or over the agent's temperature limit |
  | `fan_watchdog_hold` | the agent's watchdog set the fans to 100 % less than 5 minutes ago |
  | `fan_no_temperature` | the agent has no temperature reading yet (normal right after it started) |

  In all three cases only 100 % is accepted. On Linux the fans go back to the BMC's automatic mode whenever
  the agent stops (restart, update, reboot). So after an agent restart or update the Fans tab shows the
  automatic mode, and a fixed speed has to be set again.
* **Shut down / reboot on Windows.** The agent remembers a shutdown that was started from the panel, so it
  is still shown as pending after the agent restarted, and Cancel still works. While the elevated helper is
  stopped the agent refuses Cancel ("helper stopped: cannot cancel"): start the helper first. Cancel only
  stops a shutdown that Fairy started, never one that Windows or somebody at the PC started.
* **`only_from_panel: true`** in an agent's own config.yaml (off by default): that agent answers only the
  address of the panel that paired with it. If the panel's Tailscale address changes, the agent refuses the
  panel until you run **Re-pair** for that host.
* **Processes tab.** A Linux agent installed with this release sends no command lines (`processes: {cmdline:
  false}` in its config.yaml). Agents installed earlier keep what their config.yaml says. Set it to `true` on
  the machine to see command lines again.
* **Plugs and UPSes that report nonsense.** A value that cannot be a reading (not a number, a charge of
  250 %) is left out. The device stays in the list with its other values.

### Plugs through Home Assistant

A plug that neither the panel nor an agent can ask itself (a Tuya plug, a Zigbee plug) can still be read when
a Home Assistant on the plug's network knows it. An **agent** on that network asks that Home Assistant for the
plug's power sensor and relays the watts to the panel like every other plug it reads (Fairy-agent v0.8.0,
`type: homeassistant`; reading the watts switches nothing, and switching a plug's sockets is a thing of its
own: [Switching a plug's sockets](#switching-a-plugs-sockets)). The whole of it, with the steps in Home
Assistant, is in the agent's
[AGENT.md](https://github.com/n3ptune-cpu/Fairy-agent/blob/main/AGENT.md#plugs-that-are-in-home-assistant-type-homeassistant).
In short:

1. **Update that agent to v0.8.0 first** (build 18; the Updates page, or "Add host" from this panel). An older
   agent does not know the type and does not start with such an entry.
2. **On the agent's machine**, the token goes into the agent's secrets file, never into config.yaml:
   `sudo fairy-agent secret set HA_TOKEN` (Windows: `& "C:\Program Files\Fairy\fairy-agent.exe" secret set
   HA_TOKEN` in an Administrator PowerShell). Then the entry in the agent's own config.yaml:

   ```yaml
   power_sources:
     - id: corner-plug                      # the id the panel's links name
       type: homeassistant
       url: "http://192.168.1.10:8123"      # Home Assistant itself: http(s)://host[:port]
       token_env: HA_TOKEN                  # the NAME of the variable, never the token
       entity: sensor.corner_plug_power     # the plug's power sensor
   ```

   `fairy-agent check-config`, then restart the agent.
3. **In the panel's config.yaml**, in the entry of the agent that reads the plug, say which machine the plug
   feeds, and whether it counts:

   ```yaml
   agents:
     - id: nas-agent
       # ...
       power_links: {pc-plug: lab-b-agent, rack-plug: lab-node-pve-a}   # <device id on the agent>: <system id>
       power_exclude_from_total: [corner-plug]                          # shown, and in no total
   ```

   * `power_links` names the machine by its id, and the machine can be any machine of the panel, not only the
     one the agent runs on (an agent on one site that reads the plugs of machines on another). For a Proxmox
     node with an agent **either id works** (build 14): the node's id (`<id_prefix>node-<name>`) or its
     agent's. The watts are on the row the machine is shown as, also after a restart of the panel with the
     machine off, when it is shown under its agent's id. `system_hint: self` in the agent's entry of a plug
     (the plug feeds the agent's own machine) now works for the agent of a node as well. Where config.yaml does
     not decide which node is an agent's (see [Update unpowered hosts](#update-unpowered-hosts): `links_to:`),
     a link written with the node's id shows only while the node's row is there; `fairy admin config check`
     has a `note` line for such a link, and one for a link to an id that is no machine's.
   * `power_exclude_from_total` is for a plug whose watts are already counted another way. The usual case is
     **a plug at the input of a UPS**: the machines behind the UPS are counted through the UPS (its load, or
     their own plugs), and the plug in front of it would count them a second time. Such a plug has its own
     line on the Power page with its watts and the chip **not in total**, and is in neither the Power page's
     total nor the Overview's.
   * The device ids are the agent's own. When the agent reports no device with an id that is written here (a
     typing mistake), nothing is linked or left out for it: the panel says so once in its log ("... names
     devices the agent does not report"), and `fairy admin config check` lists what is set for each agent.
   * Hosts added with **Add host** have no `power_links` in config.yaml (their entry is not in it): link such
     an agent's plugs in the panel ([Edit host](#edit-host)), or give the plug `system_hint: self` in the
     agent's own config.yaml.
   * All three can also be changed in the panel, without a restart: [Edit host](#edit-host). A line that was
     changed there is used instead of what config.yaml says about it until it is reset there; everything else
     keeps following config.yaml.
4. A plug that cannot be read stays on the Power page and on its machine's page with the agent's words for
   why (`home assistant refused the token`, `entity not found`, `the sensor is unavailable`), also after it
   has had no reading for longer than `offline_after`.

> **A Home Assistant token is never read-only.** Home Assistant's long-lived tokens carry no limits: the
> token that reads one sensor can also switch every plug, light and lock of that Home Assistant. It is kept
> on the agent's machine only (the panel never has it), readable by root / administrators and the agent. Use
> a Home Assistant user made for this, and delete the token there when the agent no longer needs it.

`type: homeassistant` is an agent's only: the panel's own `power_sources:` refuse it ("... is read by an
agent, not by the panel"). After a refused token an agent waits before it asks Home Assistant again (5
minutes, 15, then an hour), because Home Assistant counts such a request as a failed login; the panel's own
poller has no such wait.

### Switching a plug's sockets

An admin can switch one socket of a plug or of a powerbar on or off from the Power page, when the plug is in
Home Assistant and an agent reads it (Fairy-agent v0.10.0 or newer on the machine that reads the plug). It is
**off until it is turned on at that machine**: nothing in the panel can turn it on.

**What is set where.**

* **On the machine that reads the plug**, in the agent's own config.yaml: the sockets of a plug (`sockets:`
  in its `power_sources` entry), and the block `home_assistant:` with `switching: true`, the list of sockets
  that may be switched (`switch_allow`) and the list of sockets that are never switched (`feeds_self`: every
  socket that feeds that machine itself, Home Assistant, or the network between them). The Home Assistant
  token stays on that machine; the panel never sees or stores it. The machine also needs its own check of
  approvals ([The check on the machine itself](#the-check-on-the-machine-itself)): without it the machine
  switches nothing. The whole of it is in the agent's AGENT.md, "Switching a plug's sockets"; run
  `fairy-agent check-config` after every change.
* **In the panel's config.yaml**, in the entry of that agent, two keys say what the panel cannot know by
  itself. They live in config.yaml only: no page writes them.

  ```yaml
  agents:
    - id: nas-agent
      # ...
      socket_links: {desk-bar/ch3: lab-b-agent}   # "<device id>/<socket id>": the machine on that socket
      home_assistant_system: lab-qemu-104         # the machine or VM this agent's Home Assistant runs on
  ```

  `home_assistant_system` is the row of the machine Home Assistant runs on. **Without it the panel switches
  no socket of that agent**, on or off: it could not lock the socket that feeds Home Assistant, so every
  socket has a lock that says "Set home_assistant_system for this agent in config.yaml". It has to be
  written once, as `feeds_self` has to be written on the machine. `socket_links` names the machine that
  hangs on a socket of a powerbar. A socket feeds a machine, so for a virtual machine or a container name
  its Proxmox node: a link that names a guest is taken as a link to the guest's node, in every rule below
  (the locks, the question whether the machine still runs, and the words the passkey signs), and a guest
  whose node the panel does not have is a link it cannot follow (locked). The same holds for a link that
  names an agent which does not run on a machine of its own: an agent in a guest (its entry has `links_to:`
  with the guest's id) is taken as that guest's node, and a second agent of a node (`links_to:` with the
  node's id) as the node. `links_to:` may also name another agent by that agent's id, a node's own agent
  too: the link is then followed to where that agent runs, over at most 8 agents. Where such a chain ends
  at no row the panel has, or comes back to where it began, the socket is locked.
  `fairy admin config check` prints a `WARN` for a link to an agent in a
  guest: write the node's id in the link. The only socket of a plug needs
  no line: it takes the plug's own link
  (`power_links`, or `system_hint: self`). A socket without a link is linked to nothing: it may be a lamp,
  and it may be a machine nobody wrote down, so the panel asks before every "off" for it (below). A line
  that can never work is refused when config.yaml is loaded (a name that is not `<device
  id>/<socket id>`, an id no row can have, an empty target). **A socket that is linked to an id no row has
  is locked**, on and off, until the link is put right (a typing mistake must not leave Home Assistant's or
  the panel's own socket without its lock). `fairy admin config check` lists what is set for each agent
  and prints a `WARN` for such a link where it can tell: an id that is no agent's and has not the form of
  a node's or a guest's. A mistyped id of that form (`lab-qemu-150` for `lab-qemu-105`) it cannot tell,
  because only the running panel knows the nodes and guests: there the lock on the page says it. It
  prints the same `WARN` for a `home_assistant_system` that names such an id: the panel switches no socket
  of that agent while no row has the id. The check
  also warns when an entry has `socket_links` and no `home_assistant_system`, and notes an entry with
  `home_assistant_system` and no `socket_links`, and a missing `panel_hosts` (without it the panel locks
  no socket as its own). It reads files and asks no machine, so it cannot know which agent reports
  sockets: an agent with neither key is locked all the same, and only the page says so.

  A host added with **Add host** has no entry in config.yaml, and **Edit host** does not have the two
  keys, so it cannot be given them yet: the panel switches none of its sockets, and their locks say so.
  (An entry with the same id written into config.yaml takes the place of the added one.)

**On the page.** The sockets of a plug are under the plug's name on the Power page, and the sockets that
feed a host are in that host's Power panel. Everybody who sees the plug sees a dot for each socket: green is
on, grey is off, a ring means Home Assistant has no state for it right now. Somebody who may see the
machines of some sites only does not get the sockets that feed a machine they may not see, neither name
nor state: the plug then says "2 more sockets are not shown". That holds for every way such a viewer
comes to see the plug, also when the plug is in their site and the machine that reads it is not; and a
socket whose link names no row the panel has is left out for them too. A socket that is linked to nothing is seen
with its plug. An admin has a switch where the socket can be switched, and in its place a lock with one
sentence for why where it cannot. A socket's switch is green when it is on, as everything on the page that
switches power; the switches of settings, options and pick lists are blue when on.

**One switch.** A click switches nothing by itself. The panel answers with **Confirm it's you**: the dialog
names the socket, the plug, the direction and the machine on the socket ("switch off Channel 3 (Desk
powerbar), which powers PC-B"), and Pocket ID asks for your passkey. The approval is for that one socket and
that one direction: what the machine checks is the plug, the socket, the direction and the socket's tag.
Which machine hangs on the socket, and "cut the power of PC-B while it is running", are the panel's own
words, from its links and from what it sees of that machine. So after the passkey the panel looks again
before it sends anything: when the words it would show now are not the ones the dialog showed (the PC was
started meanwhile, or went off), nothing is sent, the approval is not used, and the page says "This
changed while you confirmed. Nothing was switched: look again." A request that says "Cut power anyway"
where the panel asks no question is refused the same way. The machine that reads the plug checks the
approval itself and uses it up; then it sends Home
Assistant "turn on" or "turn off" for that socket (never a toggle) and watches the socket for up to 10
seconds. The page then says "Channel 3 is off.", or "Sent. Channel 3 does not show off yet." when the socket
did not follow in that time. When no answer comes back the page says so, and never that nothing was
switched: look at the socket.

**What the panel refuses**, before anybody is asked for a passkey:

* a socket the machine does not report as switchable (not in `switch_allow`, in `feeds_self`, switching
  off, no token for it), a machine that does not answer, and a machine without its own check of approvals;
* **locked sockets**, in both directions: the socket of the machine that reads the plugs (the agent's own
  row, the Proxmox node it runs on, or the node of the guest it runs in), the socket of the machine Home
  Assistant runs on (`home_assistant_system`; for a VM also its node), and the socket of the machine this
  panel runs on. A socket that is linked to a guest feeds that guest's node, so it is locked when the node
  is one of the three, or carries one of them: a socket linked to any VM of the node that also carries
  Home Assistant's VM is locked. A link to an agent that runs in a guest, or beside the node's own agent,
  is followed to the node in the same way, and so is each of the three: `panel_hosts` (like
  `home_assistant_system`) can name the machine, the guest, or an agent that runs in the guest, and the
  socket of the node under it is locked in each case. The Power menu and
  [Update unpowered hosts](#update-unpowered-hosts) follow `panel_hosts` by the same rule: whichever
  of them it names, the node under the panel, the guest the panel is in and the row that is named say
  "The panel itself runs here", a reboot of one of them (and a start of that guest) asks for its typed
  name, as a shutdown always does, and such a machine cannot take part in a run. So does the row of an
  agent that is the same machine: one that runs in the guest the panel is in, or on that node beside
  the node's own agent (a reboot through it is a reboot of the panel's guest or node). Another guest of
  that node is not marked, and neither is an agent in it: they go down without the panel. (Up to this build the two took `panel_hosts` as it is written, with the node
  of a guest that is named: an agent's id there marked the agent's own row and not the node under
  it.) An id in `panel_hosts` that the panel cannot follow to a machine still counts as it is written, for
  the lock and for the menu. There are five ways for that: no row has the id; the id is a guest's, and its
  node has no row; the id is an agent's and also that of a node or a guest the Proxmox API lists;
  `links_to` leads from agent to agent back to one it came over; or over more than 8 agents. But **the
  panel then does not know which machine it runs on, and holds back what could take that machine down, for
  every machine**: no socket is switched off (a socket that is on shows a lock that says so; "on" is not
  held back), a reboot of a host (a node's row, an agent's row) asks for the typed name, and no host takes
  part in a run. The run is refused as a whole: also a run that would only update a machine that is on, or
  only wake one, although neither cuts power (Wake in the Power menu is not held back). A run switches the
  machines it woke off again at its end, any of them may be the panel's, and the panel does not start a
  part of a run. The lock, the menu and the refusal say which of the five it is and what ends it: the row
  being there, or a line of
  config.yaml being corrected. It is the state of a panel in a VM that is named by the VM's id, from the
  panel's start until that Proxmox API has answered once: the seconds after a start, or longer while its
  token is refused or the node cannot be reached. Once the API has answered, the rows stay when it stops
  answering later: the panel then goes by the node it last saw, and is not in this state (it is again
  when an answer of that API no longer lists the VM). Until this build the node under such a panel had no
  mark and its socket no lock in that state.
  Naming the node next to the VM does not change it (every id must be followed); an id that no row
  can ever have keeps the panel in that state for good, and `fairy admin config check` has a `WARN` for
  one that is no agent's id and not written like a node's or a guest's. An empty `panel_hosts` is not
  that state: a panel that was told nothing about its machine marks and locks nothing as its own, as
  before. An agent must not have the very id of a node or a guest of a `proxmox:` entry (an agent
  `lab-qemu-100` next to the VM 100): the panel keeps one row for an id, so such an id names two things,
  the panel cannot tell which is meant, and treats every link with it as a link to no row (the socket is
  locked, `home_assistant_system` with it switches no socket of that agent, `panel_hosts` with it is an
  id that cannot be followed). Only two things that exist make it so, from the moment that Proxmox API
  lists the node or the guest. An id that merely looks like one (`lab-node-red` next to no node `red`,
  `lab-node-pve-agent`) is an agent's id like any other, and nothing is locked for it. The config check
  cannot know what a Proxmox API lists: it has a note for an agent whose id looks like a node's or a
  guest's, and a `WARN` only when the id is that of a node the file itself names (an agent's `node:`). It
  also warns about `links_to` that leads from agent to agent over more than 8 agents or back to one of
  them, which
  the panel does not follow either. When `home_assistant_system` names an id that is no row, no socket of
  that agent is switched, linked to a machine or not, until the id is put right, as without the key (the
  lock's sentence names the id); and a socket whose own link names no row is
  locked the same way ("linked to a machine the panel does not have: correct socket_links");
* a socket that was changed on the machine since the page was drawn, and a socket Home Assistant has no
  state for;
* **"off" for a socket whose machine still runs, or may.** A machine that answers runs, and one that is
  asleep counts too. A machine that **does not answer is not taken for off** because of that, however long
  it lasts: a link that dropped, an agent that was stopped and a machine that hangs all look the same from
  the panel. It counts as off only with a sign of it: a run of
  [Update unpowered hosts](#update-unpowered-hosts) saw the machine go off in the last 60 minutes and it
  has given no sign of life since (after the hour it "may still be running": somebody can have started it
  without the panel hearing of it), or the socket has a meter of
  its own (the only socket of a plug) and a fresh reading of it is from 0 W to under 5 W. The same meter
  at 5 W or more says that something on the socket still draws power, whatever else is known; and a
  reading below zero is no sign of anything (a meter that is put on backwards reads so for a machine that
  runs), so with it the machine is not taken for off either. (A machine that went
  to sleep by itself draws as little as one that is off: the meter cannot tell the two apart.) That
  Proxmox calls a guest "stopped" is no such sign: for a socket that is linked to a guest the machine in
  question is the guest's node, the dialog names the node ("PVE-1 is still running", with the guest the
  link names in the sentence behind the info button), and the node's name is the one to type. It is the
  same for a link to an agent in a guest: that a run saw that agent's row go off is no sign that the node
  is off, only a sign for the node itself counts. The page
  shows a dialog, "PC-B is still running" ("is asleep, not off", or "may still be running" where the panel
  has no sign either way), with the plug and the socket above the title. **Cancel** has
  the focus. **Shut down PC-B** is there when you may shut that host down from here: it opens the host's
  own power dialog, and nothing follows it. **Cut power anyway** asks for the machine's name to be typed,
  and the passkey then signs "cut the power of PC-B while it is running: switch off Channel 3 (Desk
  powerbar)": the machine comes first, and long names are shortened so that the dialog never cuts the
  sentence. It is like pulling the plug: nothing is shut down first. "On" has no such rule;
* **"off" for a socket that is linked to nothing.** The panel does not know what is plugged in, so one
  click is never enough: the page shows "Desk powerbar · Channel 4: nothing is linked. If a machine is
  plugged in here, it loses power now." with **Cancel** in focus and **Cut power anyway**. No name is
  typed (there is none), and the passkey then signs "cut the power of whatever is plugged in: switch off
  Channel 4 (Desk powerbar)". Write a `socket_links` line for a socket with a machine on it; a lamp keeps
  the question.

The locks and the question about a running machine are guards against a mistake: they depend on links
somebody wrote. What holds also against a panel that was taken over is on the machine: switching is off
unless its own config turns it on, only the sockets listed there are switched, the ones in `feeds_self`
never, one socket at most every `min_gap_s` seconds, and every switch needs a passkey approval that the
machine checks itself.

**Who may, and the log.** Admins, from a browser session (no API token), with the kill switch
(`fairy admin control disable`) stopping both directions. Every attempt is in the audit log as
`plug.switch` with who, the plug and the socket, the direction and the outcome: `ok`, `ok (not confirmed)`,
`refused (...)` or `failed (...)`; a cut has `cut: true`. `refused` says that nothing was sent to Home
Assistant. `failed` says that the request was sent, or that the panel cannot tell: no answer, or an answer of
the machine that this panel does not know. Each attempt has its own entry, the ones the panel
refuses itself too, and none is dropped. What bounds them is the limit on control requests
(`control_rate_per_min`, 20 a minute for one admin): the route applies it before it looks at anything, and a
request over it is answered "too many control requests; try again in N s" and is no attempt. The question
before the passkey and the panel's own request after it count as one each, so one admin switches at most
half that many sockets a minute. When the panel's own request after a passkey meets the limit, nothing is
sent, and that one is in the log as `refused (rate_limit)` with `approval: not sent`: the log says what
became of every approval. A switch that was sent is also a notification, shown to whoever may see the
machine on the socket. It names the machine that reads the plug as its host for admins; a viewer of some
sites (and a read token limited to some) gets the name of the machine on the socket there, so the name of
a machine of another site is not shown to them. For scripts there is nothing to call: `POST
/api/power/socket` takes a browser session only.

### Last 24 hours

Every power source has a graph of its last day: a plug, a BMC, a UPS that is listed under `power_sources`,
whether the panel reads it itself or an agent relays it. On the **Power** page, click the small chart at the
end of the source's row (or anywhere in the row; marking text there, a double click and a click with Ctrl or
Shift open nothing). On a machine's page it is in the **Power** box, on the line
of each plug that is linked to the machine.

* **What it shows.** Watts, a point a minute. The line is each minute's average; the band around it runs from
  the minute's lowest to its highest reading, so a spike of a few seconds is still in it. Above the chart: the
  day's average, lowest and highest watts with their times, and the energy. The hours are your browser's
  local time. Point at the chart, drag a finger over it or use the arrow keys, and the line above it says the
  time and the values of that minute. While it is open it gets a new point a minute (not in a tab that is in
  the background); for a source that is taken away meanwhile it says "This source is no longer reported" and
  keeps the chart it has.
* **A gap stays a gap.** A minute in which the plug, its Home Assistant or the agent that relays it did not
  answer, or in which the panel was not running, has no point. The line stops there and starts again where
  the readings do; nothing is drawn at 0 W, and the average is over the minutes that have readings
  ("Readings for 19 h of the 24 hours"). For the energy see the next point: what was used in a gap is in the
  number only where the plug's counter says it.
* **Energy.** From the plug's own kWh counter where it counts. Only its increases are added up, so a counter
  that starts again at 0 after an outage is not counted backwards. The day is judged stretch by stretch, from
  one step of the counter to the next: a stretch in which the counter stood still while the plug measured
  power (it read 0 for hours after an outage, or it has no counter at all) counts with the average watts
  times the time. And over the whole day the counter must show what the watts show, to within 5 %: what it
  shows less is added. The tile then says **partly estimated**, or **estimated** when nearly all of the
  number is (under 2 % of it estimated, it says nothing). A counter value that is a little lower than the
  one before (a plug's cloud hands out an older total now and then) is left out and is not taken for a
  restart, and a jump no device could have made is not counted.
  **Time without readings** is counted where the counter went on through it by an amount the plug could have
  used (what it used while nobody could ask it is then in the number). Where the counter went up by more
  than that, or there is no counter, that time is left out: the number is then less than the plug used, and
  when it was the counter's increase that was left out the tile says **partly estimated**.
* **Volts, amperes, kWh.** Next to the live watts (the Power page's columns, and the machine's Power box) and
  in the graph, when the device reports them: the day's range, and a second, low chart for the volts. A plug
  that is read through Home Assistant needs Fairy-agent v0.9.0 for them, and up to three more lines in the
  plug's entry in the **agent's** config.yaml, each naming a sensor of its own:

  ```yaml
      entity: sensor.corner_plug_power
      voltage_entity: sensor.corner_plug_voltage   # optional
      current_entity: sensor.corner_plug_current   # optional
      energy_entity: sensor.corner_plug_energy     # optional: the kWh counter, not a power
  ```

  Update that agent first: an agent up to v0.8.0 does not start with one of these lines in its file. The
  rest is in the agent's
  [AGENT.md](https://github.com/n3ptune-cpu/Fairy-agent/blob/main/AGENT.md#volts-amperes-and-the-energy-total-voltage_entity-current_entity-energy_entity).
* **Where it is kept.** In the panel's memory, and in one file in the data folder, `power-day.json`, written
  every five minutes and when the panel stops: the graph is still there after a restart or an update, with a
  gap for the time between. There is nothing to set and no key in config.yaml. At most 64 sources have a
  graph (about 60 kB of memory each), and at most 16 of one host; with more, the ones the panel already
  draws keep theirs and the log says so once. The file is for the graph and nothing else: one that is
  damaged is not used and is replaced, and a write that fails (a full disk) is said once in the log. Neither
  ever stops the panel or holds up a poll.
* **A wrong clock.** A panel that starts before its machine has the time (no clock of its own, the network
  not up yet) finds a file "from the future". It leaves that file alone, the log says so, and reads it as
  soon as the clock has passed the time the file was saved at; the graphs are empty until then. If the clock
  does not get there within an hour (it was the clock at the last stop that was wrong), the file is replaced
  with what the panel has measured since. The same for a clock that is ahead at the start: a file that was
  saved more than a day before the clock's time is left alone for that hour, and read when the clock comes
  back within its day. (A panel that was off for more than a day finds such a file too: it writes nothing
  in its first hour.) A single reading under a clock a day or more back is not taken;
  a clock that stays there for ten minutes is believed, and the graph begins anew. A clock set back by less
  than a day empties what was measured after the new time.
* **Renamed, linked elsewhere, removed.** The day belongs to the plug, by its id. A new name keeps it. A plug
  that is linked to another machine ([Edit host](#edit-host), `power_links`) takes its whole day along, and
  whoever may see the plug now may see that day. A plug whose id was changed starts empty. A plug an agent no
  longer reports is gone from the pages at once and from the file a day later. **Remove** of a host added
  with Add host empties the graphs of the plugs that host relays, at once, so that a machine added later
  under the same name starts with empty ones. **Re-pair** does not: it is the same machine with new tokens,
  and its plugs' graphs go on.
* **Who sees it.** Whoever sees the source on the Power page. For scripts: `GET /api/power/day?source=<id>`
  (the id as `/api/power` gives it), a list of numbers per minute with `null` for a minute without readings.

### Updates

Nothing updates on its own. Every push to `main` makes a signed GitHub release (`.github/workflows/release.yml`:
vet, test, build `fairy-linux-amd64` / `fairy-linux-arm64` with the version `<run number>-<short commit>` and the
public key from `release/signing.pub`, sign `SHA256SUMS` with the `FAIRY_RELEASE_KEY` secret, release
`build-<run number>` with the commits since the last one as notes). The job runs in the GitHub Environment
`release`: `FAIRY_RELEASE_KEY` is a secret of that environment (not of the repository), and the environment can
require the owner's approval before each release is built and signed. The one-time setup (key, secrets, first
manual install per machine) is in Fairy-agent's
[SETUP-UPDATES.md](https://github.com/n3ptune-cpu/Fairy-agent/blob/main/SETUP-UPDATES.md).

* **The panel**: `fairy update` on its host as root (or the wrapper `deploy/fairy-update` as
  `/usr/local/sbin/fairy-update`). It checks the release signature with the key built into the running binary,
  keeps `/usr/local/bin/fairy.old`, restarts `fairy.service` and rolls back if the service does not stay up and
  answer `/healthz`. It updates the program `fairy.service` starts: started from another file (a copy, an old
  download) it stops at once and names the installed one. Or **Update panel** on the Updates page (admins): the panel (user `fairy`, no root) may only
  *start* the root oneshot unit `fairy-panel-update.service` (`deploy/fairy-panel-update.service`), allowed by one
  polkit rule (`deploy/fairy-panel.polkit.rules`: user `fairy`, that unit, verb `start`, nothing else). The unit
  runs `fairy update --yes --from-panel`, takes nothing from the web request, never installs an older or the
  same version, and writes its steps to `/var/lib/fairy-panel-update/status.json`, so the page shows
  downloading, verified, restarting and "running X" / rolled back, also after the panel's restart. The button
  needs a Pocket ID sign-in from the last **2 minutes** (always, also within the usual step-up window), the
  CSRF header and the kill switch off; it is audited as `panel.update`.
  **One-time setup**: `fairy update` run by hand as root installs (or refreshes) the unit and the polkit
  rule (`apt-get install polkitd` if polkit is missing). It writes nothing before you have said yes: it
  first says what it would write, and does it after an update that went through, or, when there is nothing
  to update, after a question of its own ("Set up the Update panel button now?"; `--yes` answers both).
  After "N", an error or a rollback nothing was written. If the button says what is missing, run
  `fairy update` once more.
  **A run that was stopped** (the host restarted during the update, or systemd ended the unit at its time
  limit of 18 minutes; 10 minutes while the unit is still the one a build older than 12 wrote, see
  [Upgrading to this release](#upgrading-to-this-release), section 3): the Updates page shows a red "stopped" with "stopped before it finished (while
  downloading, <time>)" for an hour, and the button works again. Nothing has to be deleted by hand. What the
  stopped download left next to the program (`/usr/local/bin/.download-*`) is removed by the next
  `fairy update` or button run once it is older than 15 minutes. Details: `journalctl -u fairy-panel-update`.
  **One update at a time**: a second `fairy update` (or the button) while one runs ends with "an update is
  already running on this host" and changes nothing (the lock is `/usr/local/bin/.fairy-update.lock`; it
  stays there, empty).
  **Before you update to this version**: read [Upgrading to this release](#upgrading-to-this-release).
  **config.yaml and an update**: `fairy update` asks the address the service really listens on (the unit's
  `--listen`, `FAIRY_LISTEN`, `listen:`, also from a config.yaml it cannot use otherwise) and stops before
  it replaces anything when the running panel does not answer at that address. When the installed version
  refuses config.yaml (most likely a key of the release that is about to be installed), it says "update
  first, then add new config keys, then restart", warns and goes on. The **Update panel** button stops
  there, before it replaces anything ("config.yaml is not usable by the installed version: ..."), because
  a file that the new version refuses too (a typing mistake) would end with the panel down and the page
  gone.
  The file all of this is about is the one the service starts with: the unit's `--config`, else
  `FAIRY_CONFIG_FILE` from the unit's `EnvironmentFile=` / `Environment=` or from the env file the service
  reads itself, else `/etc/fairy/config.yaml`. `fairy update --config FILE` names another file. When
  systemd does not say how `fairy.service` is started, or shows a command line with a space or a quote in
  an argument (systemd prints the arguments without quotes, so where a path with a space ends is not
  certain), the update stops ("cannot tell which config file fairy.service starts with ...") and asks for
  `--config`. The unit's `Environment=` is read the way systemd prints it (an assignment with a space or a
  bracket in it stands in quotes: `"FAIRY_CONFIG_FILE=/etc/fairy/my dir/c.yaml"`,
  `"FAIRY_LISTEN=[::1]:8080"`); a line that is not written like that stops the update in the same way. A
  flag that stands twice in the unit counts where it stands last, as for `fairy serve`. The **Update
  panel** button also looks at the file the running panel was started with before it starts anything, and
  says on the page what is wrong with it.
  The next check is made by both, after the download and before anything is replaced: the new version,
  once its signature and hash are verified, checks the config file itself, with the check `fairy serve`
  starts with and `fairy admin config check` reports (the entries of `ups:` and `power_sources:`
  included). A file it refuses stops the update with the line: "the new version (...) refuses
  /etc/fairy/config.yaml: config: line 131 (ups, entry 1): ... Nothing was changed." Correct the file and
  update again. (A semantic mistake, such as an address that is not one, is named without a line.)
  All of this is what `fairy update` does from build 12 on; the program that runs today does the update, so
  an older build's has none of it ([Upgrading to this release](#upgrading-to-this-release), section 3).
  **What an update does not touch**: `fairy update` and the button never replace
  `/etc/systemd/system/fairy.service`. They replace the program; run by hand as root, `fairy update` also
  writes the update unit and the polkit rule named above. What `deploy/fairy.service` has gained since your
  install (the memory limit, the sandbox lines) is added once by hand: the memory limit as in
  [Upgrading to this release](#upgrading-to-this-release), section 4; the whole unit as in SECURITY-FIXES.md,
  to-do list, item 2.
* **Agents**: admins see, in the panel, a banner when a newer Fairy-agent or Fairy-dashboard release exists
  (dismissed per release), an arrow next to each host's agent version when it is behind (click: release notes
  and **Start update**), a dot on the menu's **Updates** entry, and the **Updates** page (every agent's version
  and state, **Update** per host, **Update all**, the panel's own version vs the latest panel release). Update is
  a control action: admin, CSRF header, kill switch, step-up sign-in, rate limit, audit (`update.agent`), and only
  for agents with `self_update: true` (needs `control_token_env`) whose own config enables it; the agent then
  downloads, verifies and installs the release itself (see Fairy-agent's AGENT.md). Viewers see none of it.
  The panel only asks; it sends no "force". What an agent of Fairy-agent 0.6.0 answers, and how to read it:
  * "an update was installed on this machine less than 10 minutes ago; refused": the agent takes one update
    from the panel in 10 minutes. The Updates page shows the host as "failed" with this reason. Wait, then
    press Update again.
  * A release whose version does not start with a build number (a local build) is refused.
  * "rolled back to the previous version": the new version did not come up, and the old one runs again. The
    machine is fine.
  * "the previous version was put back and started again, but ...": the old program was put back and started,
    but its check could not be completed. Look at the machine; it is very likely running the old version.
  * "rolling back FAILED too": the agent may be down. Look at the machine.
* Machines that are normally off: [Update unpowered hosts](#update-unpowered-hosts) wakes them,
  updates their agent and switches them off again.
* The latest releases are looked up on GitHub at most every 10 minutes, in the background and only while an
  admin uses the panel; `updates: {check_latest: false}` switches that off on a panel without internet access.
  **Check for updates** on the Updates page asks GitHub now (both the agent and the panel release) and shows
  "Up to date", "N updates available" or the error, and when GitHub was last checked. It is read-only (no
  step-up, works with the kill switch on) but admins only, browser session, CSRF header, at most once every
  30 seconds for the whole panel, and audited as `update_check`.
* **One agent release per panel.** Add host and Re-pair install the Fairy-agent release this panel was built
  against (the Add host dialog names it), not the newest one. A panel older than its agents would put the
  older agent back on a machine at Re-pair; the Re-pair dialog warns when the machine runs a newer agent than
  the command installs. So: update the agents, then the panel, then Re-pair.

### Update unpowered hosts

For machines that are normally switched off: a PC that is only on while someone uses it, a Proxmox node
whose guests do not start by themselves. **Update unpowered hosts** on the Updates page (admins; the
section under the table of machines, folded until a run is going or ended less than 10 minutes ago by the
panel's clock: **Show the machines** opens it, and what you have opened stays open until you fold it)
starts a **run**: you tick the machines, confirm once, and the panel does by itself what you would do by hand.
For each ticked machine that is off:

1. It sends Wake-on-LAN through the machine's relay (the same request as **Power on** in the Power menu).
2. It waits for the machine to come online: up to 5 minutes, and it goes on as soon as the machine's agent
   answers. (The machine has to start, get its network and bring Tailscale up first.) A machine that does
   not come online in that time is given up on and reported; nothing more is sent to it. It may then still
   be starting, or be on without its network: look at it.
3. It asks the agent to update itself, exactly as the **Update** button does: the agent downloads the newest
   signed release, checks it and installs it. The panel sends no version and no "force".
4. It waits for the result of the update, and then one minute more.
5. It asks the agent for the usual delayed shutdown with a countdown of 2 minutes. The machine's page shows
   the countdown with **Cancel**, as for every shutdown from the panel.

The page shows each machine's step while the run works, and which wait it is in ("waiting for it to come
online, up to 5 min"). The report stays there afterwards (the last 5 runs). A finished run also makes one notification: the
machines that need a look first (left on, given up on, not confirmed, not updated), each with its sentence,
then the others. When a sentence for every machine does not fit (a notification holds 1500 characters), the
others are counted and the machines that need a look are all still named; no sentence is cut. The full list
is always in "Last run" (in the section; while it is folded, one line says how the last run ended and how
many machines need a look). A run that went well is no alert, so no pop-up shows that notification; the page
that watched the run says once that it is over, in the line at the bottom ("Update unpowered hosts: run
finished · 3 machines", with each machine's sentence behind **Details**), and it stays until you close it.
A machine the report calls "is off" is shown as offline at the same moment (its dot is grey, not amber for
another minute): the run saw it stop answering after its countdown, which is what the report calls off.
While a run is going, the line under "Machines" says how many are switched on, not how many could be chosen:
none can until the run is over.

The rules, in plain words:

* **Off by default, per machine.** A machine takes part only after an admin switched it on for this: in the
  "Machines" table on the Updates page (**Show the machines**), or in the ⋯ menu on the machine's page. Switching it on asks "Confirm
  it's you". It is kept in the panel (`state.json`, `wake_update_hosts`), not in config.yaml. The machine
  needs an agent with `self_update: true`; to be woken and switched off again it also needs
  `power_control: true` and `wol` with a relay ([Agents](#agents)). The machine the panel runs on cannot take
  part. **Remove** (for a host added with Add host) switches the machine off for this as well: a host that
  is added again later under the same name starts off, like every new host.
* **A run only switches off a machine that was off before the run and that the run woke itself.** For
  that, all of this must be true: the panel had asked the machine for 15 minutes and got nothing at all (no
  answer of any kind: also no refused connection, no error answer, no connection that was taken and then left
  without an answer) when the run started; right before the wake the run asked the machine directly and got
  nothing at all either; the relay
  accepted a wake request for it (one whose answer was lost does not count: the packet may have gone out, so
  the run waits for the machine all the same, counting from before that request left, and never reports "it
  was not woken" about it, but unless a later wake request for it is accepted it leaves the machine on, with
  "the run's wake request for it got no answer, so Fairy cannot tell that the run woke it"); the machine
  first answered after it; and the uptime it then
  reported is shorter than the time since the wake, so it started after it. (That time is measured with a clock that does not move
  when the panel's clock is set, so a clock that jumps forward during the wait cannot make an old uptime
  look fresh.) If one of these is missing, the machine is left on.
* **Off, on, or not sure.** For a run a machine is one of three things, and the dialog lists them apart:
  * **Off**: nothing at all from it for 15 minutes or more. It is listed under "Off (no answer for 15 minutes or
    more)", ticked. The run wakes it, updates it and switches it off again.
  * **On**: its agent answers. It is listed under "On now: update only", unticked. The report says "It was
    on and stays on." A machine also counts as on when it refuses the connection (the machine runs, only
    its agent does not answer), when anything else than its agent's answer comes from its address (an HTTP
    error such as 401 or 500, a page that is not the agent's, a connection that is taken and then gives
    nothing), and a Proxmox node when the Proxmox API shows it as online. Nothing is sent to those; the
    report says "It is on (...), and its agent does not answer."
  * **Not sure**: its last sign of life is less than 15 minutes old. It may be restarting (a Windows Update
    restart looks like this for some minutes) or be on and out of reach. It is listed under "Not sure that
    they are off: left alone" and cannot be ticked. If a run meets such a machine, it sends it nothing, and
    the report says: "Not sure that it is off, so nothing was sent to it: Fairy takes a machine for off
    only after 15 min without an answer (it may be restarting, or be on and out of reach)."

  The 15 minutes are the default of a setting (build 14; they were fixed before): `wake_update.off_after_s`
  in config.yaml, 900, allowed 300 to 3600, and one machine can have its own (the timings below). Wherever
  this section says 15 minutes, read the value in force; the dialog and the report name it. 15 minutes is
  the safe value: a machine that restarts is silent too and comes back by itself, and with a lower value a
  restart that takes longer than it can be taken for "off" by a run, which then wakes the machine, updates
  it and switches it off as a machine it woke (`fairy admin config check` says so in a `note` line for
  every value below 900). The time counts from the machine's last sign of life: an
  answer from its agent, a refused connection, any other answer from its address (an error, a page that is
  not the agent's, an accepted connection that then gives nothing), or, for a Proxmox node, the Proxmox API
  showing it as online. Only "no route", or no answer at all to the attempt to connect, is silence.
  Each of these shows that the machine runs, so each starts the count again. A machine whose agent was
  stopped for 14 minutes (it refused the connection, and counted as on) and that then gives nothing at all
  for a minute is "not sure"; it counts as off 15 minutes after its last refusal, not before. The panel
  counts the 15 minutes itself, poll after poll: after a restart of the panel, after polling was paused for
  a machine, and for a machine that was just added, the count starts again. So for the first 15 minutes
  after a restart of the panel no machine counts as off. The silence is measured with a clock that does not
  move when the system's clock is set, and time the panel did not watch is not counted: a pause between two
  polls that is longer than the machine's poll interval allows (about half a minute at the default interval;
  the panel's host slept, the clock was set by more than that) starts the count again.
  What this cannot see: a machine that was on and out of reach for more than 15 minutes and then restarts
  by itself during the run's wait is treated as a machine the run woke.
  **A second limit: a machine switched on by a person while the run waits for it is treated as woken by
  the run.** The run cannot tell a power button from its wake packet. The window is the whole wait, not a
  moment: from shortly before the wake (a machine that is still in its firmware or boot loader gives nothing
  at all, like a machine that is off: seconds on a desktop, minutes on a server, without limit at a boot menu
  or a disk password prompt) until the run gives up on the machine (`online_timeout_s`: 5 minutes by
  default, up to 30; the wake is sent again every minute). Such a machine was off before the run, starts its
  system after the wake and reports a fresh uptime: every part of the rule is true, and it is updated and
  switched off, whoever switched it on. The same holds for a machine that starts by a firmware schedule or
  when the power returns. The panel cannot tell these apart: it would need the agent to say why the machine
  started (planned for a later agent release). That is why the report says "Came online after the wake",
  not "Woken", and why the machine's steps in the report say that it is treated as woken. Only one corner is
  cut off: a machine whose agent answers within 8 seconds of the wake cannot have been off, and is left on
  ("it was already starting"). So start a run when nobody is about to switch on a machine in its list, and
  keep `online_timeout_s` short.
* **A machine that is already on is never switched off.** When you open the dialog it is offered as "update
  only" (unticked). A machine you ticked as off that turns out to be on when the run gets to it is skipped
  and nothing is sent to it, unless you ticked "If one of these turns out to be on after all: update it
  too"; then it is updated and stays on.
* **A woken machine is switched off again also when its update failed** or was rolled back. The report says
  that the update did not work, and why (the agent's own words). The one exception: an update that never
  reports a result (15 minutes). That machine is left on and reported, because a shutdown in the middle of an
  install could leave it without a working agent. For the same reason an update request whose answer is lost
  (a timeout) is not taken for a failure: the agent may be installing. The run then goes by what the agent
  itself reports: an install that runs is waited for and its real result reported; an agent that reports no
  install after a minute was "NOT updated (the update request got no answer ...)"; an agent that does not
  say is "not confirmed" and the machine is left on. And whatever the run believes, it never asks for a
  shutdown while the agent says that it is downloading or installing an update. If such a request arrives
  late, during the shutdown countdown, the run calls the countdown off and leaves the machine on.
* **A woken machine that could not be switched off is reported as ON**: its agent did not answer again after
  the update, the agent refused the shutdown, someone cancelled the countdown, or the machine is still on 5
  minutes after the countdown ended (the run counts the countdown itself, from the moment its request was
  accepted: a machine whose clock is wrong, or a panel clock that is set meanwhile, changes nothing). The run never tries another way to switch a machine off: its shutdown
  is the agent's own, with the countdown that can be cancelled. If the agent can no longer take it (power
  control was switched off for the machine during the run), nothing is sent, also not a node shutdown through
  the Proxmox API (`node_power: true`), and the machine is left on and reported.
  When someone called the run's shutdown off on the machine's page and asked for another action there (a
  reboot, sleep, or a shutdown of their own), the run lets go of the machine as soon as its agent shows that
  action: it is reported as ON, with the action and its time, and a restart that makes it silent for a while
  is never reported as "switched off again". (An agent does not say whose a shutdown is. A shutdown of
  someone's own is told from the run's when it shows after the run's countdown is over and the agent has shown
  nothing pending in between; one that is asked for in place of the run's while that still counts down is
  taken for the run's.)
* **The report says what the run saw, not what it assumed.** Before a machine's result is written the run
  looks at it once more. An answer from its agent, or a refused connection, is "is ON". A machine that gives
  nothing at all after a shutdown was asked for, once its countdown is over and for 20 seconds, is "off (not
  answering)". That silence must be seen by the panel's own polls after the countdown's end, at least two of
  them in a row; silence from before the end does not count. A machine that was already out of reach while
  its countdown was still running, or whose polling is paused, is "not confirmed that it is off", with the
  power "on or off: not known": the run cannot tell a machine that went off from a connection that dropped.
  The same for a machine whose agent still answered after the countdown's time with no shutdown pending (the
  shutdown was called off on the machine, did not happen, or was still under way: an agent shows a shutdown
  for a minute after its time, and a machine can take longer than that to go down) and that stops answering
  later: the report says when it last answered and "not known whether it is on", never "switched off again".
  So "switched off again" (for a machine that nobody confirmed: "It switched itself off again") means that
  the machine gave no answer after its countdown's time. It does not mean that anything saw it go off, and
  in two cases the machine is on. One: it is restarted just as its countdown ends, in the last seconds,
  after the panel's last answered poll of it. It then gives the same 20 seconds of nothing, the report is
  written, and when it was the run's last machine the run is over before it answers again. Two: its
  shutdown was stopped at the machine itself, and the machine stops answering (its link drops, it goes to
  sleep, it is restarted) at the countdown's time or in the minute after it, before its agent has said so.
  `shutdown /a` typed at a Windows PC is such a stop: the PC's agent is not told, and goes on showing the
  countdown until a minute after its time. The report is not corrected afterwards, and nothing is sent to
  a machine because of it; the machine's own row shows it as online again as soon as it answers.
  A machine whose polling is paused when its shutdown would be asked for is not asked: it is left on.
  (For a Proxmox node "out of reach" begins with the first poll of its agent that got nothing, also while the
  Proxmox API still listed the node as online: that list is a little behind when a node drops out. While it
  says "online" the node counts as on, as everywhere else.)
  When the run cannot see it either way within half a minute, the result says "Asked to switch
  off, not confirmed" (or "not confirmed that it is on"), with the power "on or off: not known". So: a
  **Cancel run** that comes after a countdown has run out reports that machine as off, not as "it is ON"; a
  shutdown request whose answer was lost (a timeout) is watched like one that was accepted, and the report
  says how it ended (if the run never saw its countdown and the machine then gives nothing, that is "not
  confirmed that it is off", never "off": the request may not have arrived; the same after a **Cancel run**
  whose own request got no answer). An agent that answers and shows no countdown after such a request has not
  got it so far, and no more than that: a request can reach the agent after the panel stopped waiting for its
  answer. So the run goes on watching. A countdown that shows late is the run's own, counted from when it
  showed, and its earliest end from the last answer that showed none: a machine that goes out of reach
  during that countdown is "not confirmed that it is off", as with a request that was answered. (The run's
  own is one with the run's countdown length, or one whose agent does not say the length. A shutdown with
  another length that shows in that time was asked for by someone on the machine's page: the run does not
  take it for its own, goes on waiting for its request, and names that shutdown in the machine's history,
  and in its line when it is still pending at the end. Up to build 14 the run took it for its own.) (Where no
  answer came between the request and the countdown, the run cannot know when it began: there a link that
  drops in the countdown's last part, with a shutdown that then does not happen, can still read as off.) If none has shown 5 minutes after the time it would have ended, the report says "The shutdown request
  got no answer ... The request may still arrive: the machine then switches off ... later unless someone
  cancels that on its page", with the power "on or off: not known". And a machine that refuses the connection after its countdown (its agent stopped, the
  system hangs in its shutdown) is never "switched off": after 5 minutes it is reported as ON.
* **Nobody is asked.** The run does not look whether someone is signed in or working on a machine it woke,
  and shows nothing on its screen before the agent's own shutdown notice. Use it for machines that are off
  because nobody is using them.
* **A Proxmox node with running guests is left on.** For a node the panel reads through the Proxmox API it
  counts the guests that are not stopped; one is enough. Only a guest the API reports as "stopped" counts as
  stopped: a paused or suspended guest, one whose state the API gives as "unknown" (or not at all), and one
  whose polling is paused in the panel keep the node on as well. If the panel cannot know (the API has not
  answered since the node came online, or the machine is a Proxmox host that the panel knows only through
  its agent), the node is left on, and the report says why. "Since the node came online" is decided by the
  time of day and by the panel's steady clock, and both must agree: a list from before the node was up does
  not count as new because the panel's clock was set back. And the list must be from now: before the shutdown
  request, and at every look during the countdown, the run asks the Proxmox API anew, however seldom the panel
  polls it otherwise (`intervals.proxmox`, the poll menu), and takes only a list that was asked for after its
  own question and is not older than 20 seconds. If none comes within 30 seconds, the node is left on. The
  panel counts the guests the API lists for
  its token: **the token must be allowed to see every guest** (role `PVEAuditor` on `/`, as Add host makes it;
  a token of your own in `proxmox:` needs `VM.Audit` on the guests). A guest the API does not list for the
  token does not exist for the panel, and a node whose guests are not listed is treated as a node without
  guests: it is switched off. If the cluster lists more than the panel takes (64 nodes, 2000 guests), the node
  is left on, because the panel then does not see all of them. While the node's shutdown countdown runs, the run
  asks again every few seconds: a guest that starts or arrives on the node then (until 15 seconds before the
  countdown ends) calls the countdown off, and the node is left on and reported.
* **One run at a time**, at most 16 machines in it. A second start is refused with a message. **Update
  panel** is refused while a run is going.
* **Cancel run** is never refused because of other control requests: it has a request budget of its own (60
  a minute for one admin), and so has the **Cancel** of a shutdown countdown.
* **The limit on control requests** is 20 a minute for one admin (`control_rate_per_min` in config.yaml; it
  was 6, which switching seven machines on for these runs in a row already met). Over it the answer is "too
  many control requests; try again in N s". An agent has its own limit (12 a minute, in its own config), and
  a run sends one agent at most 8 a minute: both are unchanged.
  It starts nothing new: no further wake, no further update. The dialog asks what happens to
  the machines the run has already woken: they stay on (the default; the report lists them as ON), or they
  are still switched off again (an update that is running is waited for first).
* **A restart of the panel ends a run.** It is never continued. After the restart the page and a notification
  say which machines the interrupted run had woken and how far each one was; look at those machines and
  switch them off yourself. (The run keeps a small journal for this, `wake-update.json` in the data folder:
  machine ids, steps and times, no secrets. If that file cannot be read, no run can be started until you have
  looked at it and moved it away. The panel starts all the same, also when what is there is not a plain file
  (a link, a named pipe): the panel reads its state files only as plain files of a sane size. An empty machine entry (`null`) in the file
  is left out, with one line in the log. Every request of a run is entered in the journal before it goes
  out. If the file cannot be written (a full disk), the run sends nothing further, stops and says so, the
  machines it has woken stay on and are reported, and no run starts until the file can be written again.)
* **A machine the run lets go of during its countdown** (it was paired again, or switched off for these
  runs, while the shutdown the run had asked for was counting down) has that countdown called off first, by
  the same rule as below: the machine stays on and is reported so, and if the cancel does not get through,
  the report says that the machine may switch off, and when. (Up to build 13 the run left the countdown
  running with nobody watching the machine.)
  The run calls off only its own countdown. A machine's cancel stops whatever is pending on it, so the run
  looks first at what the agent shows: a shutdown with another countdown length than the run asked for was
  asked for by someone in its place (on the machine's page: 10 s, 1, 5 or 15 minutes; the run's is
  `shutdown_delay_s`, 2 minutes unless you set it) and is left alone; the report says so and when the machine
  switches off. And after a **Re-pair** the id may be another machine: the run sends nothing until the agent
  that has the id now shows the run's own countdown (the same end, the same length). If it never does, the
  report says that the run does not know whether the machine it woke switches off, and when it would (power
  "on or off: not known"); look at that machine. If the run had already sent a cancel before the Re-pair, the
  report says so too: one that got no answer may have arrived, and then that machine stays on. (A shutdown
  you ask for with exactly the run's countdown length in the place of the run's cannot be told apart and is
  called off like the run's. So is any shutdown on a machine whose agent does not say the length of its
  countdown, which an agent from before that field does not: the run takes it for its own. Keep
  `shutdown_delay_s` different from the Power menu's 10 s, 1, 5 and 15 minutes, as the default is:
  `fairy admin config check` says so in a `note` line when it is one of them.)
* **The kill switch stops a run**: nothing further is started, and what was woken stays on and is reported.
  A shutdown countdown the run had already started is called off (the one request a stopped run still sends,
  and only while that countdown can still be running: after its end the run sends nothing, so that an action
  someone asked for on the machine's page since is not called off; the same holds for **Cancel run**). The
  cancel is also sent when the run's shutdown request had got no answer: it may have arrived. When the agent
  answers "nothing is pending" to it, the request may still arrive later: the run asks again every 10 seconds
  for as long as it would itself wait for that request (until 5 minutes after the countdown's end, also when
  the stop comes after that end), and calls off the countdown that shows. If none shows, the machine's line
  says that the request may still arrive, with the power "on or off: not known".
  While the agent shows another action as pending in that time (a reboot somebody asked for on the machine's
  page, or a shutdown with another countdown length than the run asked for), no cancel is sent, and the line
  names that action. (A shutdown that somebody else asked for in that time with exactly the run's countdown
  length cannot be told from the run's own: the cancel calls it off.)
  What the agent shows is what its latest poll brought: while a cancel is being repeated the run has the
  machine polled every 5 seconds, however seldom it is polled otherwise. (An action asked for in the seconds
  before a cancel is not seen yet, and a machine whose polling is paused is not polled at all: there the
  cancel still calls off whatever is pending.)
  One case inside the countdown in which it is not sent: the machine's agent already shows another action
  than the run's shutdown as pending (someone called the shutdown off on the machine's page and asked for a
  reboot, say). The agent's cancel would call that one off, so the run sends none, and the machine's line
  says which action is pending.
  A cancel that does not get through is tried again every 10 seconds until the countdown's end, and if none
  gets through, the machine's line says so and names the time it may switch off.
  Calling a countdown off is the one control action that works while the kill switch, or the power switch of
  a host, is on: the page's **Cancel**, the Power menu's **Cancel pending** and **Cancel run** only ever stop
  an action. The audit entry of such a cancel says that control was off.
* Everything is in the audit log: who started the run, with which machines, and every wake, update,
  shutdown and result (`wakeupdate.*`, `power.wake`, `update.agent`, `power.shutdown`, each with the run's
  id).

What to know before the first real run:

* **Windows: switch Fast Startup off** on the PCs that take part (Control Panel, Power Options, "Choose what
  the power buttons do", untick "Turn on fast startup"; or `powercfg /h off`). With Fast Startup, "Shut
  down" is a kind of hibernate and Windows keeps counting its uptime, as it does through sleep and
  hibernate. The run then cannot tell such a PC from one that was on all along, and leaves it on. That is
  the safe side (a PC that was asleep may have someone's open work), but it is not what you want for a PC
  that was shut down. The report says so as a warning: "It answered after the wake but did not look freshly
  started (up for ...): it may have been asleep, or use Fast Startup. It was left on." A machine you sent
  to sleep from the panel is shown as "asleep or off" and is listed apart in the dialog, not ticked.
* The wake needs what **Power on** needs: Wake-on-LAN enabled in the firmware and on the network card, and
  a relay agent in the same network that is on.
  For a Proxmox node with an agent (`node:`), write its `wol:` in `systems:` under the node's id,
  `<id_prefix>node-<node name in small letters>` (for example `lab-b-node-pve-b`), not under the agent's id.
  The panel also finds that entry after it was restarted while the machine is off, when the machine is shown
  under its agent's id until its Proxmox API answers again: **Power on** and a run can wake it then too (up
  to build 12 they said that no Wake-on-LAN was set up). For that the panel must know from config.yaml alone
  which node is the agent's, and it only takes what leaves no doubt:
  * `links_to: <the node's id>` in the agent's entry says it outright, and always counts first.
  * With one `proxmox:` entry, `node:` is enough: the node is `<that entry's id_prefix>node-<name>`.
  * With several `proxmox:` entries, the entry is the one whose `id_prefix` the agent's own id begins with
    (agent `lab-b-agent`, `id_prefix: lab-b-`); an empty `id_prefix` never counts. When the id begins with
    the `id_prefix` of more than one entry (`lab-` and `lab-b-`), the longest one counts, so a host whose
    `id_prefix` begins with its site's needs no `links_to:` (up to build 13 it did). If the id begins with
    none of them, give the agent `links_to:`.
    A node worked out this way is said, so that you can see a wrong one: one line per agent in the panel's
    log at start and a `note` line of `fairy admin config check`, "agent lab-b-agent (node: PVE-B) -> node
    lab-b-node-pve-b: inferred from id_prefix lab-b- ...; set links_to in the agent's entry to override".
    It is wrong for an agent of the entry with the shorter prefix whose id happens to begin with the longer
    one (an agent on the cluster `lab-` that is called `lab-b-2-agent`): give that agent `links_to:`.
  * No other agent's entry may mean the same node (the same `node:` name, or a `links_to` to it): then
    each of these agents needs its own `links_to:`. With several `proxmox:` entries a `node:` name can
    mean the node of that name of every entry: two hosts whose node is called `pve`, each with an agent
    `node: pve`, need `links_to:` on both agents.

  The rows follow the same decision (build 14): an agent is shown as a part of the node the configuration
  names, and of no other. Up to build 13 the rows took the first node of that name that was there, in the
  order of the `proxmox:` entries, so with two entries that both have a node `pve` an agent could be shown
  inside the other host's row, and what was pressed on that row (shut down, restart, fans, update) went to
  that agent's machine. Where config.yaml does not decide (the cases above that need `links_to:`) the rows
  go by the node's name, but never against the agent's id: an agent whose id begins with the `id_prefix`
  of a `proxmox:` entry is a part of that entry's node (the longest `id_prefix` counts) or has a row of its
  own, and is never shown inside a node of the same name of another entry. Only an agent whose id begins
  with no `id_prefix` is put into the first node of that name that is there, which can be another
  machine's: give it `links_to:`. The row of a node belongs to one agent, the first in config.yaml that
  names it; a second agent that names the same node keeps a row of its own.

  Where the panel cannot tell, nothing is guessed for Wake-on-LAN: the machine has none until its Proxmox
  API has answered once. Every agent whose node config.yaml does not decide is named once in the panel's
  log at start and by `fairy admin config check`, with the row it is shown in and what to add: a WARN line
  when a `systems:` entry is written for such a node (that entry is not found for the agent), a `note`
  line otherwise.
* The run paces itself: at most 8 control requests a minute to one agent (an agent accepts 12 a minute; the
  rest stays free for what you do in the page). With many machines behind one relay the wakes follow each
  other more slowly; nothing is lost.
* The timings can be changed in config.yaml (`wake_update:`, see `deploy/config.example.yaml`): how long to
  wait for a machine (default 300 s), the pause before the shutdown (60 s), the countdown (120 s), the
  pacing, and after how long without an answer a machine counts as off (`off_after_s`, 900, 300-3600). A
  value outside its range stops the panel at start with the key and the line; that includes 0, which does
  not mean "the default" here. For the default leave the key out.
* **The timings can also be changed in the panel** (build 16): the Updates page, **Run timings**, next to
  the start button. Admins, from a browser session. The dialog has the six timings of a run, each with the
  number in seconds and its reading next to it ("360 s = 6 minutes"), and where the value comes from:

  | In the dialog | Key | Range | Asks you to confirm it's you |
  |---|---|---|---|
  | Counts as off after | `wake_update.off_after_s` | 300-3600 s | by itself, **every time** it is changed |
  | Wait for a woken machine | `wake_update.online_timeout_s` | 60-1800 s | by itself, when it gets longer |
  | Pause before the shutdown | `wake_update.settle_s` | 10-600 s | inside the usual window |
  | Shutdown countdown | `wake_update.shutdown_delay_s` | 10-3600 s | by itself, when it gets shorter |
  | Requests a minute | `wake_update.agent_requests_per_min` | 1-30 | inside the usual window |
  | Time for the second passkey | `approval.run_approval_wait_s` | 60-3600 s | inside the usual window |

  * **config.yaml stays the default.** The panel does not write it. What you change is kept by the panel
    (`state.json`, `run_timings`) as one decision per timing and used instead of config.yaml's value of
    that timing: **changed here**, with **Reset**, which takes the decision out so that config.yaml's
    value counts again. A timing you did not change follows config.yaml, also when config.yaml is edited
    later. A value that is config.yaml's own is not stored. `fairy admin config check` lists every changed
    timing with config.yaml's value, and makes its notes (a time below 900 s, a countdown that is also one
    of the Power menu) from the values in force.
  * **The ranges are config.yaml's**, checked by the panel before it asks you to confirm anything; nothing
    below 300 s for "counts as off" or below 10 s for the countdown can be stored, typed or come into
    force through an edited `state.json` (such a value is ignored with a warning, and config.yaml's
    counts).
  * **Why three of them ask by themselves.** "Counts as off after" decides when a run takes a machine for
    off. A machine that was restarting for longer than that and comes up while the run waits for it looks
    like one the run woke, and the run can switch it off after its update. (One that was only out of reach or
    asleep does not look freshly started: it is left on.) So every change of it needs its own confirmation,
    also the second one a minute after the first, and the confirmation says what the number means ("A
    machine that is silent for longer than 6 minutes counts as off. If it was restarting and comes up
    during the run, the run can switch it off after its update."). A machine with its own value (Edit host,
    or config.yaml) keeps it. A shorter countdown leaves somebody at the machine less time to cancel. A
    longer wait for a woken machine makes the time longer in which a machine that a person switches on is
    treated as woken by the run. A confirmation given for something else a minute ago does not count for
    these.
  * **What you confirm is what is saved.** "Confirm it's you" lists the change with the value before and
    after. When somebody else changes the timings between your Save and your confirmation, so that your
    request would now do something else than that list said, nothing is saved ("The run timings were
    changed by somebody else after you pressed Save ..."): look at the dialog again and press Save.
  * **A change counts from the next run.** A run that is going keeps the numbers it started with, to its
    end: its countdowns, its waits, its pacing and what its passkeys signed. The page shows the run's own
    numbers in the run and the new ones in the dialog.
  * **A countdown above 10 minutes** is not taken by a run for a machine that checks passkey approvals
    itself. While such a machine uses the panel's countdown and the number in the dialog is above 10
    minutes, the dialog says so in one line ("1 machine checks passkey approvals itself and uses this
    countdown. A run that wakes it does not start while the countdown is above 10 minutes."). The start
    of such a run starts nothing, and its message names where the number comes from: "the panel's, set in
    Run timings", "the panel's, wake_update.shutdown_delay_s in config.yaml", "its own, set in Edit host"
    or "its own, wake_update.shutdown_delay_s of its systems: entry in config.yaml".
  * **A run uses the timings its start dialog showed.** The dialog sends what it showed with the start.
    When a timing (the panel's, or a listed machine's own) was changed while the dialog was open, nothing
    is started and nobody is asked to confirm ("The run timings are not the ones this dialog showed any
    more ..."): open the dialog again. The same when a timing is changed between your click on Start and
    your passkey ("The run timings were changed after you pressed the button ..."). "Confirm it's you"
    names the two timings that decide what is switched off ("A machine counts as off after 15 minutes
    without an answer; shutdown countdown 2 minutes"), and a listed machine's own where it has them.
  * Every change is in the audit log (`wakeupdate.timings`, each timing with its old and its new value)
    and in the bell. API tokens cannot read or change the timings.
  * One machine's own two timings are changed in **Edit host** on the machine's page (group
    [Run timings](#the-machines-own-run-timings)), or set in config.yaml (the next point).
* One machine can have its own `off_after_s` and `shutdown_delay_s` (build 14): a `wake_update:` block in
  its `systems:` entry, same ranges (300-3600 and 10-3600), any other key in the block is refused. An admin
  can also change the two for one machine in the panel
  ([Edit host, Run timings](#the-machines-own-run-timings)); what is changed there is used instead of the
  block's value of that key until Reset:

  ```yaml
  systems:
    - {id: pc-a, wake_update: {off_after_s: 360, shutdown_delay_s: 30}}
  ```

  A key that is left out is the panel's. The entry is found under both ids of a machine (the Proxmox node's
  row `<id_prefix>node-<name>` and its agent's id); written under both with different values, the larger
  one counts. The run uses the machine's values for everything about that machine: when it counts as
  off (still the unbroken silence the panel counted itself, see above), the countdown its agent is given,
  how long the run waits for it to go off, and the sentences of the report. The dialog says them in the
  machine's line when they are not the panel's. One machine has one `systems:` entry: two entries
  with one id are refused when config.yaml is read ("systems: two entries with the id ..."; `fairy update`
  asks the new version about the file first and stops before it replaces anything). Write the block into
  the entry that has the machine's `wol:`. The one exception is a machine added with "Add host" with
  Wake-on-LAN, whose `wol:` entry the panel makes: for it, write an entry in config.yaml with its id and
  nothing but `wake_update:`; the panel puts the two together. An entry whose id is no machine's (a typing
  mistake) is a `note` line of `fairy admin config check`.

### The check on the machine itself

Normally the panel decides: you confirm an action in the panel ("Confirm it's you"), and the panel sends it
to the machine with its control token. Whoever has that token, or the panel itself, can then do the same
without you. With **the check on the machine itself** the machine decides: before it changes its fans, shuts
down, restarts, sleeps or updates its agent, it verifies a Pocket ID approval (your passkey) that was made
for exactly that action. It checks offline, with Pocket ID's signing key that it has pinned. The panel only
carries the approval; it cannot make one and cannot skip the check.

It is off for every machine until you turn it on, and machines with an older agent work as before.

**1. Create a second client in Pocket ID**, next to the one the panel signs in with:

| Field in Pocket ID | Value |
| --- | --- |
| Name | `Fairy PC actions` (this is the name Pocket ID shows when it asks for the passkey) |
| Callback URL | `<public_url>/auth/approval/callback`, for example `https://panel.example.com/auth/approval/callback` |
| Public Client | **off**, and the client secret as `FAIRY_APPROVAL_CLIENT_SECRET` in `fairy.env`. On works too (nothing to store), but then a person who is on a machine's list and has that machine's control token can get an approval from Pocket ID without the panel: no entry in the panel's Audit log, and the kill switch is not asked. |
| PKCE | on |
| Requires Re-Authentication | **on**. This is what makes Pocket ID ask for the passkey every time. Without it Pocket ID answers from its own session, and the machine refuses the approval as too old (after Pocket ID's 60 seconds of grace). |

Do not reuse the sign-in client: the panel refuses the same Client ID for both (it does not start, and
`fairy admin config check` says "approval.client_id is the sign-in client's Client ID ..."), and the machines
accept only approvals made for this one.

**2. Tell the panel** (config.yaml), then restart it:

```yaml
approval:
  client_id: "<the Client ID of Fairy PC actions in Pocket ID; not the sign-in client's>"
  # issuer: https://id.example.org     # only if it is another Pocket ID than oidc.issuer
  # users: ["<Pocket ID user id>"]     # may approve too, besides the panel's admins and a host's owner
  # owners: {Straw: "<Pocket ID user id>"}   # who the owner label "Straw" is in Pocket ID
```

`sudo fairy admin config check` shows the client, the callback address to enter in Pocket ID and whether the
secret is set (present / not set, never its value). The Pocket ID of the approvals must be at an `https://`
address: a machine takes no other. With an `http://` one the panel starts, says so in its log and in the
config check, and every machine is "Not ready: the issuer must be https". nginx needs no change: the callback is under `/auth/`
like the sign-in's. With `deploy/nginx.example.conf` that is at most 10 round trips a minute per address
(burst 10), sign-ins included.

**3. Turn it on.** The **Approvals** page (admins; in the menu, next to Updates) lists every machine with how
its check stands (on, off, not supported, offline, needs accepting) and says "N machines are
ready for the check on the machine itself", with the button **Turn on the check for N machines** (when no
machine is ready there is no button, and one line says so). A row has one button, **Approval**, which opens that
machine's own dialog (it reads **Review**, in red, when the machine waits for an accept: nothing is accepted in
the row). A row has no button while the panel has nothing of the check to open for its machine: an agent that
says nothing about the check and has no record in the panel ("not supported", or one the panel has not heard
from since it started), or a machine that has no row on the Overview right now (its dialog is its row's; when
it waits for an accept, the row says "needs accepting", and the button comes with the machine's row). A machine's own page has the button **Approval** in
its header, and the dialog behind it has **Turn on** for that machine. The Updates page keeps one line with a
link where an update meets the check. Turn on is deliberate and proven:

* The dialog shows exactly what each machine will trust: the Pocket ID address, the client id, the signing
  key(s) Pocket ID publishes right now (key id and thumbprint) and the list of people who may approve there,
  by name and user id. By default these are the panel's admins and the host's owner, if `approval.owners`
  says who that is in Pocket ID; `approval.users` adds people. The list is never empty.
* You confirm **once**, with your passkey at Pocket ID, for all chosen machines (at most 64). Pocket ID's
  page names the client you made (`Fairy PC actions`); the panel shows its **Client ID** only, because a
  client's name is Pocket ID's to know. If Pocket ID answers "redirect_uri ... is not registered for this
  client", `approval.client_id` is another client's (usually the sign-in client's), or the Callback URL is
  missing in that client.
* Each machine accepts its new trust only together with that approval, and only if the approval verifies
  with the very values it is asked to trust. So a wrong address, client id, key or user id is found now, not
  at the first shutdown. Nothing is written otherwise.
* The result is shown per machine and written to the Audit log: accepted, the proof was refused, already
  set, offline, or "not known": the machine was sent its trust and gave no answer, so it may have been
  written. Look at the machine's **Approval** then; if it shows the check on and "Not on record", accept its
  id there.

**Afterwards it is locked.** The panel cannot change or remove a machine's trust, and neither can anybody
with the panel's tokens. It is changed only on the machine, as root / Administrator:

```
fairy-agent helper-trust show                  # what this machine trusts, and whether it can be used
fairy-agent helper-trust set --fetch-keys      # after a key rotation at Pocket ID: pin the new key(s)
fairy-agent helper-trust set --user <id> ...   # another list of people (the users given replace the list)
fairy-agent helper-trust set --new-machine-id  # on a machine made from a copy of another one's disk
fairy-agent helper-trust clear                 # off again: nothing needs an approval; the panel can Turn on once more
```

**Which machine an approval is for.** Every approval names the machine it is for, by a **machine id** in that
machine's trust file, and a machine accepts only an approval with its own id. A machine cannot tell whether
another machine has the same id, so the panel keeps the id it has **on record** for each host
(`machines.json` in the data folder, written like the other state files, mode 0600) and makes every approval
with that one, never with what a host answers at that moment. An id comes on record in two ways only: when you Turn on from the panel (the
panel makes it up), or when an admin accepts the id a host shows (below). Never because a host shows it: a
machine id is no secret, and a host that answers in another machine's name would show that machine's id.
The record belongs to the host's entry: a host you remove in the panel loses it, and a host you add in the
panel starts with nothing on record, whatever was kept for its id before. The record of a host you take out
of `config.yaml` or rename there does not count from the next start on (a line in the log says so): under its
new name the machine is "Not on record" and needs one accept. Such a record is not deleted from
`machines.json` for that. A host that is only missing at one start (an added host whose tokens file could not
be read, a list of added hosts that was moved away, a typing mistake in an id) has its record again when it
is back under the same id.
In the panel, admins see it in the host's Approval dialog (the **Approval** button on the host's page; hover
"Machine id"); other users and API tokens get no id from the panel. It is a name, not a secret: a machine shows its own id to whoever may read its `/metrics`,
and the machines of one batch see each other's (Known limits, below).

From then on the record counts. The Overview shows a red key sign behind the host's name; on the host's page
the **Approval** button is red, with a red line under the header; and the dialog behind that button and the
Approvals page say which of these it is:

* **the host has the check on and no id is on record for it** ("Not on record": the check was set on the
  machine itself or from another panel; or its id came on record "at first sight" in an earlier build of
  this panel, which counts as none now);
* **the host shows another id** than the one on record ("Machine id changed": its trust was set anew on the
  machine, or something else answers in its name);
* **two hosts have the same id** (a machine made from a copy of another one's disk, or a host that hands the
  panel's questions on to another machine): both are flagged, because each would accept an approval made
  for the other;
* **a host that had the check shows none** any more.

While a host is flagged, the panel asks it for no approval and sends it no fan, power or update request,
and it is in no run. An admin resolves it in the host's dialog: press **Review** in its row on the Approvals page, or **Approval** on the host's page, and in the dialog **Accept
this machine's id** (not on record), **Accept this machine's new id** (changed) or "Accept that its check is
off", in a browser, behind "Confirm it's you", with an entry in the Audit log. Before you accept an id,
compare it with the machine's own: on the machine `fairy-agent helper-status`, line `machine id:`. A
machine that answers in another's name shows the other's id. "Confirm it's you" says the same and shows the
id **in full**, on a line of its own that can be selected (and under it the id on record, where there is
one): what comes on record is exactly the id that dialog showed. The comparison catches something that sits
between the panel and the machine, and an agent that answers in another's name. It does not catch a host
whose own administrator is hostile: only the real machine being on record in this panel stops that.
For two hosts with one id, one id is accepted for one host only. The host that has the id on record has the
button **This host keeps its machine id**; the other one has no button: its dialog names the host that keeps
the id and says what to do (on that machine `fairy-agent helper-trust set --new-machine-id`, then accept the
new id on its page). A host that shows an id which is on record for another host never gets it, however it
came to show it, and the panel refuses an accept for it, whoever sends the request. Two hosts that are both
not on record and show one id each have the button, and the first accept decides. Every accept is for the
id the dialog showed: a machine that shows another one by the time you have confirmed is refused ("it
changed while you were confirming"). Accept only when you know why it changed.

**What you see afterwards.** A fan, power or update action on such a machine opens the usual dialog, which
now says that the machine checks this itself and, in one line, what your passkey signs ("shutdown in 60 s",
"fan zone 1 to 30%"), and then Pocket ID asks for your passkey under the name of that client ("Fairy PC
actions", if you named it so). One passkey per action: the panel's own 3-minute window does not count for these machines.
Two exceptions, both decided by the machine and shown in its Approval dialog:

* **Fan window** (default 30 s, at most 60): after one approved fan change, further fan changes on that
  machine need no new approval for that long, so a slider can be moved.
* **Shutdown after boot** (default off): one shutdown without approval shortly after the machine started.
  It is set on the machine (`helper-trust set --boot-shutdown N`).

**Update all** asks for one approval that covers every machine with the check on; each machine verifies its
own entry. The dialog lists every machine the button will update: the ones that check it, the ones that are
not sent to (and why), and the ones without the check, which are updated on the same confirmation. What is
sent afterwards is that list: a machine that was not in it (it did not answer when you pressed the button)
gets "not sent", and the next press is for it. The
result is a count ("2 started, 1 not") with one line per machine behind **Details** (started, refused, not
sent, offline, no answer), and it stays until you close it. A machine whose request got no answer of its
agent (a timeout, 502, 504) may have started all the same: it is "no answer", counted apart ("1 started, not
known for 1 (no answer)") and never under "not". The button's number, the dialog's list and that count are
the same machines; one that was not answering when you pressed the button is "skipped", not counted.

**Cancel** of a pending shutdown, restart or sleep needs no passkey and no "Confirm it's you", with or
without the check: an admin's session in a browser is enough, so a 10-second countdown can be stopped in
time. If the machine had already begun to switch off when the cancel reached it, the page says "Too late"
and not "cancelled".

A shutdown, restart or sleep request that got no answer of the machine's agent ("no answer (http 504): it may
have arrived") may be counting down although the page shows no countdown yet. For the time such a request
can still arrive (its delay plus 5 minutes) the Power menu offers **Cancel pending** for that machine, and
the cancel is sent to its agent whatever the page shows. The agent's own answer is shown as it is ("... may
still be scheduled: send the cancel again"); when it answers that nothing is pending, the page says exactly
that and not "cancelled". Without such a request a cancel is sent only while a countdown shows, as before.
The panel keeps this in memory: after a restart of the panel Cancel is there again once the countdown shows.

**Update unpowered hosts** takes a machine with the check on when its agent is Fairy-agent v0.9.0 or
newer (see "Machines with the check in a run" below). A machine with the check on whose agent is older is
not taken into a run: its row says "needs Fairy-agent v0.9.0 or newer to be in a run",
before and after "Switch on", also while the machine is off and after a restart of the panel (the panel has
it on record).
Update it and switch it off on its own page. "Switch on" for a machine that no run can take asks one
question, and it says both things: no run can take it for now, and once that is over a run you start may
wake, update and switch it off. Nothing is switched on before that question was answered (the API refuses
the switch with `ask_first` until the request says `"asked": true`, or comes back from "Confirm it's you").

#### Machines with the check in a run

A machine that checks passkey approvals itself does nothing for the panel alone, also in a run. A run with
such machines takes two passkeys:

1. **The start.** The dialog lists every machine with what the passkey signs for it. For a machine that is
   off, that is a *ticket*: "once up it switches itself off after 960 s (notice 120 s) unless a second
   passkey confirms: update to *version*, shut down in 120 s". The machine was off, so the ticket answers no
   question of the machine; what ties it to its machine is the machine id Fairy has on record. For a
   machine that is on (update only), the passkey answers the machine's own question for its one update.
2. **The confirmation.** When the woken machines are up, a strip on every page says **Your passkey is
   needed**, with the names and the time left (`approval.run_approval_wait_s`, 10 minutes unless you set it, in
   config.yaml or in the panel with [Run timings](#update-unpowered-hosts); less when a
   machine that came up long before the others would switch itself off sooner: the strip counts a time in which
   every waiting machine can still be confirmed); the bell, the
   tab's title and a notification (pushed to ntfy / Discord where that is set up) say the same. One click
   and one passkey confirm all machines that wait: each is asked for a fresh question for exactly its update
   (to the version shown) and its shutdown (with the countdown shown), and each checks the answer itself.
   Only then does the run send the update and the shutdown, once each, and the machine lets them through
   for 26 minutes. A run is confirmed once: by the first confirmation a machine accepts. If no machine
   accepts (the person who confirmed is not on the machines' own list of people who may approve), the run is
   not confirmed: the strip stays, with its time and "*name* tried: no machine accepted", and an admin whose
   passkey the machines take can still confirm. Whether a machine is confirmed is, like "armed", what the
   machine itself shows: a confirmation that reached it twice is refused the second time ("this run is
   confirmed already"), and one whose answer was lost may have arrived. Such a machine is not sent another
   confirmation. When its agent shows this run as confirmed, it is confirmed, and it is updated and switched
   off; until its agent was read, or the time to confirm is over, the panel does not say that nothing was
   confirmed, and a notification at the end of that time says that a confirmation is still open.

Nobody confirms: **not confirmed, not updated.** A machine that took its ticket (it is *armed*) switches
itself off again by itself, with a notice of 2 minutes on its screen. Whether a machine is armed is what the
machine itself shows, whatever the panel was answered when it handed the ticket over: a ticket that reached
the machine twice is refused the second time, and the machine is armed all the same. Fairy says "stays ON"
of a machine only after its agent has shown that no run is on it; the run's report says "It switched
itself off again" only when the machine's last word was that it is armed or counting down and it then gave
no answer after its countdown's time (what that proves and what it does not: "The report says what the run
saw", above). A machine that was not armed stays ON, and the report says
so and why. **Keep on** calls a machine's switch-off off. It is in the machine's row of the run on the
Updates page, and, once nobody is asked any more, in a strip of the machine's own on every page with the
time it switches itself off. It is the cancel of the Power menu, and after it Fairy reads what the machine
itself says. Only "cancelled" is reported as "stays ON"; anything else is "NOT cancelled ... it may switch
itself off at HH:MM". Two things to know. Keep on is a control action: when your sign-in is not recent, the
panel first asks you to confirm it's you (one passkey tap), and inside the 2-minute notice that tap comes
out of the two minutes. And while a ticket whose request got no answer can still arrive (up to 8 minutes
after the start), a cancel that finds no run has ended nothing: Keep on then answers "Not known until
HH:MM ...", and the run repeats the cancel until that time and reports what the machine shows then. In the report, a machine nobody confirmed has the chip "... · not updated".

What the panel holds, and for how long: the approval of the start (the ticket) is kept **in the panel's
memory only**, for at most 7 minutes after the passkey (`valid_s` 420; the machines refuse it after that),
handed to each machine once and never again, and dropped when every machine had its part, when it is 7
minutes old, or when the run ends. The same approval is also what answers the own question of a machine that
was ON when the run started (update only): it is sent with that machine's one update request, once. It is never written to a file (not `wake-update.json`, not
`state.json`, not the audit log), never logged and never sent to a browser. All a ticket lets its holder do
is make a machine with the right id that *started after the ticket was signed* switch itself off again;
Fairy hands it only to a machine that its own run woke, by the same evidence a run needs before it shuts a
machine down. The approval of the confirmation lives for the one request, as every approval does.

- **A restart of the panel during such a run** forgets the ticket. The run is reported as interrupted, as
  always, and for every machine the report says what the machine will do: "It was armed: it switches itself
  off at about HH:MM ... unless that is cancelled", "Fairy does not know whether it is armed", or "it is
  ON". "It was ON: nothing of this run switches it off" is said of a machine that was not armed only when
  the run had read from its agent, before the restart, that no run is on it; otherwise the report says that
  this is not known, and by when the machine would switch itself off. The strip names the armed machines, with **Keep on**, also when no run is going.
- **No run with two hosts that share a machine id**, whoever was said to keep the id: a ticket is tied to
  the id alone. Give one of them its own id (Approvals).
- **A machine of the wake list that turns out to be on** gets nothing: the ticket is for a machine the run
  wakes. Update it on its own page.
- **The elevated helper (Windows)** is what counts a ticket's wait and switches the PC off again. Fairy
  does not stop it while a run is live on the machine ("Stop helper" is refused, with the reason), and a
  helper that is stopped during a run is a warning in the machine's row.
- **The shutdown countdown** of such a machine is at most 10 minutes (`wake_update.shutdown_delay_s`, or
  its own in `systems:`): a longer one is refused at the start. The refusal names where the number comes
  from (config.yaml, Run timings, or Edit host), and those two dialogs say it before, under their fields.
- **The times a passkey signs** come from the timings in force at the start, also when they were changed in
  the panel ([Run timings](#update-unpowered-hosts)), through the same limits: an armed machine never
  waits for more than an hour, and the time to confirm gives way to that. A run keeps what was signed; a
  timing changed between the start dialog and the passkey starts nothing.
- Machines without the check are in the same run as they always were: one passkey at the start, no wait.

**When something is wrong** the page says which thing, not "failed":

* **broken**: the machine has a trust file it cannot use and refuses fan, power, update and plug requests
  until it is repaired on the machine (`fairy-agent helper-trust show` names the reason). The Overview and
  the Updates page flag such a machine.
* "approval refused (…)": the machine did not accept the approval; the reason is in brackets (`user`: you
  are not on its list; `token_key`: Pocket ID has a new signing key, run `helper-trust set --fetch-keys` on
  the machine; `clock` / `auth_time`: the machine's clock or the age of the passkey use).
  `nonce`: what answered is not the machine the panel has on record for this host; do not try again, look
  at the host.
* "The helper that runs on ... is older than its agent" (Windows, after an update of the agent): press
  **Stop helper**, then **Start helper**, next to the host's name. Until then the machine refuses fan, power,
  update and plug requests.
* "Try again in N s": the machine has had its requests for this minute (it counts questions, actions and
  cancels apart). The panel does not try again by itself.
* A long refusal shows its first sentence; the machine's own words are behind **Details**, and the message
  stays until you close it.
* API tokens cannot give an approval: a control token gets 403 for these actions on such a machine.
* A plug's socket is switched only through such a machine, and always with an approval, also on a
  machine whose other actions need none: see [Switching a plug's sockets](#switching-a-plugs-sockets).

**Known limits.**

* One approval that covers several machines (Turn on for several, Update all) is sent to each of them with
  the whole list of entries, so every machine of that batch receives the machine ids of the others. Each
  machine needs the list to work out what the passkey signed. An id alone opens nothing: it names a machine,
  and it comes on record for a host only by Turn on or an admin's accept. But what a machine of the batch
  receives is the whole approval, so it also holds a usable approval for the other machines' entries: whoever
  has that copy and another machine's control token can start the action that was approved for that machine
  (exactly that one, for example its update, and nothing else) once, as long as that machine has not used
  its entry itself and its challenge lives (15 minutes for an update). What would close it: sending the
  other machines' entries as hashes, which is a change of the protocol and needs a later agent release.

**Windows and Linux** are treated the same by the panel. On Windows the elevated helper
(`fairy-agent-helper`) checks what goes through it and the agent checks the rest with the same trust file;
on Linux the agent checks everything. The Approval dialog says who checks ("Checked by").

### Add host

Admins: **Add host** on the Overview. Give the machine's Tailscale name (the panel reaches it at
`http://<name>:9101`; an address can be given instead), its system (Windows / Linux), site, options (power
control, self-update, Wake-on-LAN relay, a local UPS through NUT, Core Temp on Windows, IPMI on Linux), whether
it is a Proxmox node (`node:`), and optionally its Wake-on-LAN MAC(s) and the relay that wakes it. The panel
makes a one-time join code (160 random bits, shown once, grouped as `ABCD-EFGH-...`, valid 15 minutes, single
use; the panel keeps only a key made from it, in memory) and one command:

Linux:

```
f=$(mktemp) && curl -fsSL --proto '=https' -o "$f" BASE/install.sh && echo "SH_HASH  $f" | sha256sum -c - && printf '%s' 'CODE' | sudo env FAIRY_RELEASE_URL=BASE sh "$f" --sums-sha256 SUMS --join-stdin --pair-v2 --panel PANEL [options]
```

Windows (PowerShell as Administrator, one line):

```
$u='BASE'; $b=(New-Object Net.WebClient).DownloadData("$u/install.ps1"); if ((([Security.Cryptography.SHA256]::Create().ComputeHash($b) | ForEach-Object { $_.ToString('x2') }) -join '') -eq 'PS1_HASH') { $env:FAIRY_JOIN_CODE='CODE'; try { & ([scriptblock]::Create([Text.Encoding]::UTF8.GetString($b))) -ReleaseUrl $u -SumsSha256 SUMS -PanelAddress PANEL -PairV2 [options] } finally { Remove-Item Env:FAIRY_JOIN_CODE -ErrorAction SilentlyContinue } } else { throw 'install.ps1 is not the release the panel checked: not run' }
```

The panel fills in every value. The words in capitals only show where its values are (the two lines are the
same as in Fairy-agent's AGENT.md, "Add a host from the panel"):

| In the line | What the panel puts there |
| --- | --- |
| `BASE` | the address of one release, `https://github.com/n3ptune-cpu/Fairy-agent/releases/download/build-<number>`. Never `latest`. |
| `SH_HASH`, `PS1_HASH` | the SHA-256 of that release's `install.sh` / `install.ps1`. A script with any other content is not run. |
| `SUMS` | the SHA-256 of that release's `SHA256SUMS` file, which the panel checked with its own release key. |
| `CODE` | the one-time join code. |
| `PANEL` | the panel's Tailscale address (an IPv4 address such as `100.64.0.10`, an example value). Only this address may pair. |
| `[options]` | what you ticked. Linux: `--power-control`, `--self-update`, `--wol`, `--ipmi`, `--proxmox`, `--ups` or `--ups-name NAME`. Windows: `-PowerControl`, `-SelfUpdate`, `-Wol`, `-CoreTemp`, `-Ipmi`, `-Ups` or `-UpsName NAME`. |

On a Proxmox node the Linux line has no `sudo` (run it as root).

The command never runs "the latest" script. It names one Fairy-agent release: the one this panel was built
against (the Add host dialog shows it: "Installs Fairy-agent release build-N"; `enroll: {agent_release:
build-N}` in config.yaml picks another). Before it shows a
command the panel downloads that release's `SHA256SUMS`, `SHA256SUMS.sig`, `VERSION`, `install.sh` and
`install.ps1` and checks them with the release key built into the panel (`release/signing.pub`); a panel build
without the key, an unreachable GitHub or a bad signature refuses Add host (HTTP 503) instead. The command runs
the script only if its SHA-256 is the one the panel checked, and points it at the same release. It also passes
the SHA-256 of the `SHA256SUMS` the panel verified (`--sums-sha256 <hash>` / `-SumsSha256 <hash>`): the
installer refuses any other `SHA256SUMS` before it trusts a line of it, so even a first install rests on the
panel's key.

The join code is on no program's command line, where every user of the machine could read it while the
installer runs. On Linux the shell's own `printf` writes it to the installer's standard input
(`--join-stdin`); on Windows the line sets it as an environment variable of that PowerShell window
(`FAIRY_JOIN_CODE`), which the installer reads and removes. On Windows the script is never a file before it
runs: the line downloads it into memory, checks the SHA-256 of exactly those bytes and runs them, so nothing
can be swapped between the check and the run. (The line stays in the shell's history with the code, which is
single-use and valid 15 minutes.) There is one form of the command per system; a release whose install script
cannot take it (anything before Fairy-agent v0.6.0) is refused, see below. The installer
checks every file it downloads against `SHA256SUMS` and its signature, installs the agent like the manual install, makes its tokens on
the machine and waits for the panel. The panel asks the machine about every 15 seconds (13 to 17), which stays
inside the agent's limit of 5 pairing requests a minute, so pairing follows the command within about 17 seconds.
If the agent still answers that its limit is reached (something else is asking it too), the panel waits 30 and
then 60 seconds between requests and says so in the dialog; the code stays valid. The dialog follows the pairing
(waiting -> paired -> online) and Cancel stops it. Creating a code is a control action (admin, CSRF, kill switch,
step-up sign-in, rate limit, audit `host.add` / `host.pair`); API tokens cannot do it.
When the code was made right after "Confirm it's you", the page fetches it once. The panel gives it only to the
browser and address that confirmed, and only while that confirmation still counts; anyone else who holds the
session cookie gets 403 and the code stays where it is.

Pairing is `POST /pair` on the agent, answered once, only to the panel's address, at most 5 tries a minute; then
the agent switches pairing off for good. The panel speaks **pairing v2** only. The command carries `--pair-v2`
(`-PairV2` on Windows), so the installer stores a key made from the join code instead of the code's hash. Every
request of the panel carries a new random value and a check value made with that key; the agent answers only
such a request, with its tokens encrypted and authenticated under a key bound to both the join code and the
request. So the panel knows the answer comes from the machine the code was given to (anything else that answers
at that address is not added, and the audit log says so: `host.pair unverified`), and nobody who reads the
exchange learns the tokens. Hosts paired this way show "Pairing: verified" on their page; hosts added by an
older panel show "not verified" until they are re-paired. The join code proves that the answer comes from a
machine the command was run on; which machine that is, the panel cannot know. The dialog and the audit entry
therefore show what the machine calls itself next to the address you typed ("it calls itself AGENT-2, at
agent-2", example names): look at it when you add a host.

There is no fallback to the old exchange, in which the panel sent the same proof every time and the agent
answered with its tokens in clear:
- A Fairy-agent **release** whose install script does not know `--pair-v2`, or takes the join code only on
  its command line (older than Fairy-agent v0.6.0), is refused by Add host and Re-pair (HTTP 409) before any
  code is made; the message names what the script lacks. Choose a newer one with
  `enroll: {agent_release: build-N}` or update the panel.
- An **agent** from before pairing v2 that already runs on the machine answers the panel's request with an
  error. The dialog then says the agent is too old and must be updated first. Nothing is lost: the command
  shown in the dialog installs the newer agent, and the panel pairs with the same code as soon as that agent
  is up (the code stays valid for its 15 minutes).
- Such agents stay monitored and controlled as before; only pairing them again needs the newer agent.

**What the dialog says while it waits.** The panel asks the machine until it pairs, the code runs out (15
minutes) or you press Cancel. None of the answers below ends the Add host or uses up the code. The dialog
shows a sentence; the API (`GET /api/admin/enrollments/{id}`) also has a `hint` for some of them.

| What answers at the address | The dialog says (start of the sentence) | `hint` |
| --- | --- | --- |
| nothing, or the machine is off | "waiting for the machine (...)" | |
| a new agent that has no join code yet (404 `pairing_inactive`) | "the agent answers but has no join code yet: run the command" | |
| an agent from before pairing v2 (400 `bad_request`, or no `/pair` at all) | "the Fairy-agent on that machine is too old for this panel" | `agent_too_old` |
| a new agent that holds a code for the old pairing (400 `wrong_version`) | "the agent on the machine holds a join code for the old pairing" | `legacy_join_code` |
| an agent that holds another code (403 `wrong_code`) | "the agent has a different join code (an older command?): run this one" | |
| an agent that was given another panel address (403 `wrong_address`) | "the agent refuses: the panel address in the command (...) is not where the panel connects from" | |
| an agent whose limit of 5 pairing requests a minute is reached (429) | "the agent has answered all the pairing requests it takes in one minute" | `rate_limited` |
| something that says "paired" but cannot prove it has the code | "not added: something answers at ..., but it is not a Fairy agent that has this join code" | `unverified_answer` |
| a name that leads to an address outside Tailscale | "not contacted: ... is not a Tailscale address" | `not_tailscale` |
| any other answer (for example 415 or 500) | "the agent answered 415" | |

For `agent_too_old` and `legacy_join_code`: run the command shown in the dialog on the machine. For
`unverified_answer` the dialog also shows a yellow box, "Not a Fairy agent". Nothing that such an answer
contained is used or stored. If the command has not run on the machine yet, another program or another machine
answers at that address: check the name and the address. If it has run: Cancel, make a new code, run the new
command. When the code runs out in that state, the Add host ends as "expired" and still says what answered.

Hosts added this way are kept in `<data_dir>/managed-hosts.yaml` and their tokens in
`<data_dir>/secrets/agent-<id>.json` (0600), not in config.yaml; both are merged at start (an id in config.yaml
wins and the managed one is skipped with a log line) and checked by `fairy admin config check`. A list that
holds no host while tokens of added hosts are still in `secrets/` (the file was emptied, cut off or lost) does
not stop the start, but it is said: one WARN line at the start, on the Add host dialog and in the config check.
Their page has
**Re-pair** (a new code, e.g. after the panel lost the tokens) and **Remove** (stops polling, deletes the tokens;
the agent stays installed until uninstalled on the machine); both ask for the host's name to be typed and a
step-up sign-in, and are audited. A host that the panel left out when it started (its tokens file is damaged,
or its entry no longer passes the check) has no page: the Add host dialog lists it, says what is the matter
as it is now ("its tokens file agent-box-a.json is not valid JSON": the file's name and the kind of thing
that is wrong; the log and `fairy admin config check` have the whole of it), and has its **Re-pair** and
**Remove**. It is out of that list as soon as it is removed, or paired again. An Add host under the name of
such a host is refused ("the panel already has a host with the id box-a (BOX-A, added with Add host) that is
not polled right now ... Re-pair that host, or Remove it first"): it would take that host's place in the
list, and with it what was changed for it in [Edit host](#edit-host).
An added host whose id config.yaml has too is listed there as what it is: the machine is polled, as
config.yaml's entry, and the copy Add host made is not used. **Remove the unused copy**, there and on the
machine's page, takes only the copy away (its entry in the list and its tokens): what Edit host changed for
the machine, its model name and its switch for "Update unpowered hosts" stay. (Up to build 14 that Remove
took the model name and the switch with it.) Such a copy is not paired again: the panel would refuse what
the machine answers. Hosts in config.yaml are not changed by the panel. What a machine answers on
Re-pair is checked like a new host's, against everything else the panel has: an answer that would collide with
another host or Proxmox node is refused and the host stays as it was. A host that is its own Proxmox node must
answer with the node name it was added as, unless **The node was renamed** is ticked in the Re-pair dialog.
If it answers without a Proxmox API token (the node has joined a cluster, or the command could not make a
token), it is kept as a plain host and the dialog says so: its own node and guests are no longer shown, and
its agent is not attached to any node, also not to a node of another cluster that has the same name. To show
it as a node again, Re-pair once more when the node can make its token, or add its cluster under `proxmox:`
in config.yaml.
When the machine runs a newer Fairy-agent than the release the command installs, the Re-pair dialog says so
before the command is run; when the agent that answers afterwards is an older build than before, the dialog
and the audit entry (`host.repair`) say that an older build was installed.

Add host and Re-pair only pair over Tailscale. An address outside 100.64.0.0/10 and fd7a:115c:a1e0::/48 is
refused in the dialog, and a name is checked every time the panel connects to it: when it leads anywhere else
(the local network, a stale record), no connection is opened and the dialog says where the name leads. Over
Tailscale the path is encrypted and addresses are authenticated, so nobody outside the machine can listen to
the pairing or answer in its place. `enroll: {allow_non_tailscale: true}` in config.yaml switches the check
off for machines that are only reachable over another network (default: `false`).

The check covers pairing and nothing after it. Once a host is paired, the panel polls it at the same name
with its tokens, like every agent in config.yaml, and those requests are not checked against the Tailscale
ranges: they are plain HTTP to wherever the name leads at that moment, the read token goes with every poll
and the control token with every action, and an answer is not signed. This is the same as for every agent in
config.yaml and it has not changed in this release. Keep the names of your hosts on the tailnet (MagicDNS
names or 100.x addresses); a name that a local DNS server can answer is only as safe as that network.
A host's tokens go only to the address they were stored with: when a host is removed or paired again, a
request that was still to be made for the entry of before is not sent, so after a **Re-pair** to another
machine the old address never gets the new tokens. (Up to build 14 a poll that started in that instant
could carry the new read token to the old address.)

The two refusals that are on by default, and how each is changed:

| The panel refuses | Why | To change it |
| --- | --- | --- |
| a Fairy-agent release or agent that is too old for pairing v2 | the old pairing cannot prove which machine answered | no setting: there is no way back to the old pairing. Use a newer release (`enroll: {agent_release: build-N}`) |
| an address outside Tailscale | only there the path is encrypted and the addresses are authenticated | `enroll: {allow_non_tailscale: true}` in config.yaml, then restart the panel |

`enroll: {panel_address: 100.x.y.z}` in config.yaml is the address the command gives the agent. It is optional:
without it the panel finds its own Tailscale address at start (logged once as `Add host: panel address`, and
shown in the Add host dialog as "Panel address: 100.x.y.z (auto)"): the 100.64.0.0/10 address of an interface
named `tailscale*` (else the only such address of any interface); when there is no such interface (tailscaled
with `--tun=userspace-networking`, e.g. in an unprivileged LXC) it asks tailscaled itself over its LocalAPI
socket `/var/run/tailscale/tailscaled.sock` (`GET /localapi/v0/status`, 2 s timeout). On Linux that socket is
0666 and tailscaled gives every local user read-only access, so the `fairy` user needs no
`tailscale set --operator=fairy`. A Tailscale IPv6 (fd7a:115c:a1e0::/48) is only used when there is no IPv4,
and only shown: agents pair over IPv4, so set `panel_address` then. Set it too when the panel has several
Tailscale-range addresses, or the agents reach it at another address. The panel must resolve MagicDNS names (or
give the address).

**A new Proxmox VE node** (panel and Fairy-agent v0.4.2): "Is it a Proxmox node? → Yes: a new node". The Linux
command gets `--proxmox`; run it as root on the node. There `fairy-agent join` makes the panel a read-only API
token (user `fairy@pve`, role `PVEAuditor` on `/`, token `fairy@pve!panel-<node>` without privilege
separation; a re-run replaces only that token) and the agent hands it to the panel once, with its own tokens.
The panel then keeps the token secret with the host's tokens in `<data_dir>/secrets/agent-<id>.json` (0600) and
the node's CA (`/etc/pve/pve-root-ca.pem`) in `<data_dir>/secrets/pve-<id>-ca.pem`, adds a `proxmox:` entry for
the node at once (standalone, `id_prefix` `<site>-<node>-`, which must not clash with another entry's; URL
`https://<the host's address>:8006`, certificate verified against that CA for the node's name, which Proxmox's
own certificate lists: `tls_server_name`), and attaches the agent to the node. If the certificate is not issued
for that name the host page and the Add host dialog say so (`pvecm updatecerts --force`, then `systemctl restart
pveproxy`). **Remove** takes the node and its guests away too and shows the one command that deletes the token
on the node (`pveum user token remove fairy@pve panel-<node>`). Standalone nodes only: for a node in a cluster
the command says so and the host is added without the token (write the cluster under `proxmox:` by hand). A
hand-written `proxmox:` entry keeps working and wins on the same id. `tls_server_name` can also be set on
hand-written entries.

### Moving Proxmox connections into the panel

Run `sudo -u fairy fairy admin import-proxmox` to preview all YAML connections.
Use the same config path as the service. Run it again with `--apply` to write
`managed-proxmox.json` and `config.proxmox-migrated.yaml` in the data directory.
The original file remains active. Existing paired nodes stay separate.

Back up config.yaml. Review the candidate, which replaces the Proxmox block with
`panel_proxmox: true`. Install it as config.yaml with the original permissions,
keep fairy.env and the CA files, run `sudo fairy admin config check` and restart
Fairy. Back up managed-proxmox.json with your panel data. A missing or unreadable
store stops startup. Restore the original YAML before rolling back the binary.

### Host management

Open **Host management** in the sidebar as an admin. The Proxmox table lists
panel connections. The agent table includes standalone computers and agents
attached to nodes. Use **Add host** for pairing, **Edit host** for monitoring
settings, and **Re-pair** or **Remove** for panel-managed agents.

After the one-time YAML migration, Proxmox edits apply to the live poller.
**Test** checks read access to every saved endpoint. **Add connection** needs
an ID, name, HTTPS origins in failover order and a read-only API token. New
connections use the system trust store. Install your Proxmox CA on the dashboard
host first if necessary. Existing CA settings are kept. Enter a fresh token for
a new destination. A connection with a power token cannot add new destinations.
**Remove** stops monitoring the connection and its guests. It does not change
Proxmox or uninstall agents. Check node links before removing a connection.

**Move tokens to panel** tests the read token and stores it and any separate
power token under `<data_dir>/secrets/` in a file with mode 0600. These files
contain plaintext credentials. Protect them and back them up together with
`managed-proxmox.json`. The table shows the source of the credentials. No
secret value is returned to the browser. Edit can rotate the read token.
Power actions are never tested by sending a power command.

Fairy leaves `fairy.env` alone. Move each connection, run `fairy admin config check`
and verify polling. Remove a Proxmox variable only after every consumer has
moved off it. Keep the session and OIDC secrets. Retain the original YAML and
environment backup for rollback, as builds before this change cannot read panel
credential references. Do not downgrade without restoring those backups.

**Send message** appears for an online desktop that opts in via its Fairy tray.
Requires an admin browser session, a control token and enabled controls. This
plain-text notification needs no extra Pocket ID approval. An accepted message
is queued for up to 60 seconds. OS settings can suppress it. The audit entry
records the target and outcome without the message text.

### Moving config.yaml agents into the panel (`fairy admin import-agents`)

Agents written into `config.yaml` can be moved into the panel's own list, so that they are kept like a host
added with Add host (`managed-hosts.yaml`, tokens in `secrets/`) and `config.yaml` no longer has to be edited
for them. It moves the `agents:` entries and the `systems:` entries of their Wake-on-LAN and BMC power-on. It
does not touch `proxmox:` (use `import-proxmox` separately) or anything else.

What is carried over: name, url, site, group (when it differs from the site), `node`, `links_to`, power control,
self-update, Wake-on-LAN relay, `power_links`, `power_exclude_from_total`, `ups_powers`, `ups_names`,
`socket_links`, `home_assistant_system`, `fan_control` (the vendor; its token is the host's control token),
`dwservice_url`, `verify_tls`, and the Wake-on-LAN / BMC power-on entry of the host. The read and control
tokens are copied from the environment variables the entries name into `secrets/agent-<id>.json` (0600).
Changes made in Edit host stay: they are kept under the host's id, which does not change.
An entry with `node:` and no `links_to` was linked to its Proxmox node by the `id_prefix` its id begins with; the import
writes that node's id as `links_to` (and says so in a note), so the node's page finds the host and shows Re-pair.

What is refused (nothing is written then): an entry with `tags:` or `owner:`, one with two different control
tokens (`control_token_env` and `fan_control.control_token_env`), a missing or short token variable, and a
config.yaml that would be invalid without the moved entries. A `systems:` entry with a name, labels,
`dwservice_url` or `wake_update` stays in config.yaml.

The service user cannot read `fairy.env` and root must not write the panel's state, so the command runs as the
service user with the environment passed in. It is a dry run unless `--apply` is given:

```
sudo bash -c 'set -a; . /etc/fairy/fairy.env; exec sudo -E -u fairy fairy admin import-agents'
sudo bash -c 'set -a; . /etc/fairy/fairy.env; exec sudo -E -u fairy fairy admin import-agents --apply --windows PROJECT-REBUILD-ID'
```

`--windows ID,ID` names the agents that run Windows (every other one is taken as Linux; Re-pair makes its
command from that), `--only ID,ID` moves just those, `--out FILE` says where the new config is written.
config.yaml is never changed by the command: it writes `<data_dir>/config.migrated.yaml` (config.yaml without
the moved entries) and prints the three commands that put it in place and restart the panel. Until then the
old entries win and the copies in the panel are skipped with a log line. The hosts are shown as "not verified"
(they were not paired with a join code); Re-pair replaces that with a verified pairing. The `AGENT_TOKEN_*`
lines of the environment file are no longer used by moved hosts and can be deleted once they are seen online.

### Edit host

An admin can change a machine's options in the panel: the machine's page, the ⋯ menu, **Edit host**. The
dialog has the machine itself at the top ([its name, its site and its Wake-on-LAN](#the-machine-itself-name-site-wake-on-lan),
and [its own run timings](#the-machines-own-run-timings)) and under it three sections of links:

| Section | What a tick means | The field it stands for |
|---|---|---|
| **UPS** | this machine is on that UPS (the UPS sign on its row; who sees the UPS) | `ups_powers` |
| **Plugs** | the plug's watts are this machine's (the watts on its row; who sees the plug) | `power_links` |
| **Total** | the plug counts in the total | `power_exclude_from_total` |

These three are fields of an agent's entry in config.yaml, and they decide what is **shown** where. Nothing acts on
them: no power action, no Wake-on-LAN, no run of "Update unpowered hosts" reads them. In particular a UPS
link never shuts a machine down when the UPS runs on battery: it shows the UPS on the machine's row, and
decides who can see the UPS and its notifications. The dialog's info button says so.

* **config.yaml stays the base.** The panel does not write config.yaml (it cannot: the service has no write
  access to it). What you change is kept by the panel (`state.json`, `host_options`) as one decision for each
  line you changed, and laid over the agent's entry each time the agent is polled. Each line of the dialog
  says where its value comes from: **from config.yaml**, or **changed here** with **Reset**, which takes the
  decision of that line out so that config.yaml's value shows again. For a host kept in the panel's own list
  (added with Add host, or moved in with `fairy admin import-agents`) the first one reads **from host settings**
  and Reset goes back to the host's saved settings, because config.yaml is not where those values come from. The same works for a host added with
  **Add host**, whose entry has no such fields: this is how such a host gets its links.
* **A link belongs to the machine that reads the device.** "Rack UPS powers PC-B" is a line in the entry of
  the NAS whose agent reads the UPS, not in PC-B's. You tick it on PC-B's page; the panel stores it with the
  NAS and says so ("read by NAS"), in the dialog, in "Confirm it's you" and in the audit log.
* **A changed line is used instead of config.yaml's word about that line, and nothing else is.** "Rack UPS
  powers PC-B", ticked here, stays so until Reset, also when you later edit `ups_powers:` of the NAS's entry
  in config.yaml to say otherwise about PC-B and the rack UPS. Everything you did not change here follows
  config.yaml, as before: the same UPS and another machine, the other plugs. So a change made on PC-B's page
  never changes or freezes what config.yaml says about PC-A, and a Reset on PC-B's page puts back that one
  line of PC-B. The dialog says "Changed here: used instead of config.yaml until Reset.", and `fairy admin
  config check` lists every changed line with what config.yaml says about it. A tick that puts a line back to
  what config.yaml says is the same as Reset.
* **A plug has one place.** Linking a plug here takes it from the machine it was on, and the line says so
  ("linked to PC-B (was on PC-A)"); that is the one way a change on one machine's page changes another's.
  Unticking it here links it to nothing (it does not go back by itself); PC-A's page then shows the line as
  changed, and Reset there, or a tick, gives it back.
* **A link decides who can see the device.** Someone who may see the machines of one site sees a UPS or a
  plug when it is linked to a machine of that site; one that is linked to nothing is seen with the machine
  that reads it (a UPS or plug with a site of its own on the Users page: by that site, whatever it is linked
  to). So a tick here can show a device to another site's viewers, or take it from the site that saw it.
  The dialog says so before you save ("Viewers of Home will see UPS Rack UPS"), and so do "Confirm it's you"
  and the audit entry. What such a viewer is then shown is what a link written in config.yaml always showed:
  the device, whose id begins with the id of the machine that reads it (`nas-agent/rack`), and nothing else
  about that machine.
* **It counts with the next poll** of the machine that reads the device (seconds; no restart). While that
  machine's polling is paused or it does not answer, the old links stay.
* **A Proxmox node with an agent has two ids.** A plug's link is stored with the agent's id and follows the
  machine to whichever row it is shown as. A UPS link is stored with the id of the row shown at that moment,
  as in a hand-written config.yaml: ticked while the machine is shown under its agent's id (after a restart
  of the panel with the machine off), it is not on the node's row afterwards. Tick it again there.
* **Who may:** admins, from a browser session (no API token), with "Confirm it's you" inside the usual
  window. Every change is in the audit log (`host.options`, with before and after) and in the bell.
* **Remove** of a host takes what was changed for it with it, and every changed line about it that is kept
  with other machines (the audit entry lists them, and says whose view of a UPS or plug that stays this
  moves); **Re-pair** keeps them. A host that is **added** starts with nothing: whatever the panel
  still kept under its id (from a machine of that name that was taken out of config.yaml, say) is taken out
  when it is paired, before anything of the host is stored, with an entry in the audit log. When that cannot
  be done (state.json cannot be written), the host is not added and the Add host dialog says why: nothing
  was stored, and a new code tries again.
* **Changes that have no line any more can still be removed.** Two kinds of change cannot be seen or reset
  on any line, and every Edit host dialog says how many of each there are:
  * about **machines that are gone**: a change kept with an id that is no machine of the panel any more, or
    one that names such an id ("3 stored changes are about machines that are gone."). **Remove** takes them
    out, with the same confirmation and audit entry as every change. A host added with Add host that the
    panel left out at its start (its tokens file is damaged; the Add host dialog says "Re-pair it") is not
    gone: what was changed for it is kept, and counts again after the Re-pair.
  * about **a UPS or plug that its machine does not relay right now** ("2 stored changes are about a UPS or
    plug that is not relayed right now. Kept: they count again when the device is back."). The panel cannot
    tell a device that was taken away from one whose NUT or Home Assistant is down for a moment: both are
    an answer without the device. So these are kept, and Remove does not touch them. **Remove anyway** lists
    them by device, and Save then takes out exactly the listed ones (and none that is relayed again by then).

  Neither kind is used meanwhile. While a machine is silent, nothing is known about its devices: its changes
  are in neither count, and they have their lines again when it answers.
* **What you confirm is what is saved.** When a save asks you to confirm it's you, the confirmation lists
  every line it will change, with the value before and after. When somebody else changes this host, or a
  setting one of its values comes from (Run timings, the site on the Users page), before you confirm, so
  that your request would now do something else than that list said, nothing is saved ("This host, or a
  setting its values come from, was changed by somebody else after you pressed Save ..."): open Edit host
  again and press Save. A Reset that said "back to Run timings: 900 s" never leaves the machine with
  another number. A long list is compared whole: the confirmation lists 32 lines and says how many more
  there are ("and 9 more lines that are not listed here"), and every line counts. The site is kept in another file than the rest: when the rest of a change is refused,
  its site is taken out again, unless somebody gave the host another site in that moment (theirs stays).
  If the site cannot be taken out, the answer says so: "The new site of this host was stored and could
  not be put back; the rest of this change was not saved."
* **A damaged override never stops the panel.** Whatever is under `host_options` that is not what Fairy
  writes is ignored with one warning in the log (and a WARN line of `fairy admin config check`);
  config.yaml's value counts for it. `fairy update` is not affected: its check reads config.yaml only.
  What is merely under a name this version does not know (a newer version wrote it, and the panel was rolled
  back) is not used either, and it is left in the file as it is: a save in the older panel does not lose it.

#### The machine itself: name, site, Wake-on-LAN

| In the dialog | What it changes | Where it is kept |
|---|---|---|
| **Name** | the name the machine is shown under, everywhere in the panel | `state.json`, `host_options`, `hosts` (over `name:`) |
| **Site** | who can see the machine | `users.json`: the same setting as on the Users page |
| **Wake-on-LAN** | the network cards a wake packet is for, which machine sends it, the port; or no Wake-on-LAN at all | `state.json`, `host_options`, `hosts` (over `wol:`) |

* **Name.** One line, at most 64 characters, and not the name of another host. It is on the machine's row
  at once. Nothing is addressed by it: the id, the address and the tokens stay what they are, and **Remove**
  and **Re-pair** of a host added with Add host keep asking for the name it was added under. The typed
  confirmation of a power action asks for the name the row shows.

  Because that name is what you type to confirm a power action, **Edit host and Add host do not give a host
  a name that another host has, and "the same name" is what you cannot tell apart**: `PC-A`, `pc-a`, `PC‑A`
  with another kind of hyphen, the same in full-width letters, and the same in letters of another alphabet
  that look like these (a Cyrillic or Greek `А`) are one name, and so are `Relay A` and `relay  a` with more
  spaces. What you can see stays a name of its own: `PC-A.` with a dot and `PC-Á` with an accent are not
  `PC-A`.

  A word of a name is written in one alphabet. A word ends at a space, a hyphen, a digit or any other sign,
  so `Сервер-NAS`, `ПК-Dell` and `Дача PC` are names. One word with Latin letters and Cyrillic or Greek ones
  in it is not taken, and the message names the word: `Dоn` with a Cyrillic `о`, and also `μServer` with the
  Greek letter mu (type the micro sign `µ` of your keyboard, which is no Greek letter, or `uServer`).

  What is compared, in **Edit host** and in **Add host**:
  * the names the other hosts are **shown** under;
  * the name **config.yaml** has for another host (its row's own name and its agent's `name:`), also while
    that host is shown under a name given here: a Reset there can then never make two hosts of one name;
  * a name that is **kept for a host that is not shown right now**: a host added with Add host that is not
    polled at the moment ("Re-pair it"), or a name in `state.json` for a machine that is away. It comes back
    under that name;
  * in Edit host also the name of a **guest** (its shutdown and its stop are confirmed by typing it). Add
    host does not ask for guests: a virtual machine that gets an agent of its own is added under its name.
    The names of UPSes and plugs are never compared: nothing is confirmed by typing one, and nothing is done
    to a device by its name.
  * **not compared:** a name a machine reports itself (its hostname, or the node name its agent reports).
    Add host compares the name you type for the new host, not what the machine says it is called.

  **Reset** (or config.yaml's name typed back) is refused while another host was given that name in the
  panel; the message names that host, which is renamed first. The name a host has, sent again, is never a
  change and never refused. Add host asks twice: before the join code is made, and again when the machine
  has paired (the name can be given to another host in between; then the host is not added and the dialog
  says so). **Re-pair** asks nothing about the name. An agent that is added for a Proxmox node the panel
  already has may be called like that node: it becomes a part of the node's row.

  What is **not** checked: `config.yaml` itself. Two agents that are given one `name:` there by hand are
  accepted, both rows show that name, and a typed confirmation then goes to the row you clicked: the name
  alone does not say which of the two.
* **Site.** The choices are the sites of the Users page, and the dialog stores what that page stores (one
  setting, two places to change it; `fairy admin sites` shows it). The first choice is the default:
  config.yaml's `site:`, or "No site (admins only)". A site decides who **sees** a machine: its row, its
  guests that have no site of their own, and the UPSes and plugs that follow their links to it. It decides
  nothing else. Only admins control anything, and an admin sees every site, so there is no admin who is
  limited to one site, and nobody can lock themselves out. Before you save, the dialog lists whose view moves
  ("Viewers of Home will see PC-A and 2 guests of it"), and so do "Confirm it's you" and the audit entry.
  In the audit log a site changed here is there twice: in the `host.options` entry of the save, with the
  rest of it, and as a `site.assign` entry like the one the Users page writes (same target, `site` and
  `before`, and `via: Edit host`), so a search for `site.assign` finds every change of a site. If somebody
  else changes the same host's site in the moment between your look and your save, their change stays and
  yours is refused: open the dialog again.
* **Wake-on-LAN.** Three things can be changed, and they are what **Power on** and a run of "Update
  unpowered hosts" send from then on:
  * the **MAC address** (up to eight, for a machine with several network cards). It must be the address of
    one network card: the broadcast address, the all-zero address and every multicast address (the lowest
    bit of the first byte set, as in `01:00:5e:...` or `33:33:...`) are refused, and ignored in a
    `state.json` written by hand;
  * **Sent by**: one of the machines that are already set up to send wake packets (`wol_relay: true` in
    config.yaml, or the "Wake-on-LAN relay" option of Add host). Whether a machine may send wake packets at
    all is not set here;
  * the **port**, 9 or 7.

  Unticking "This machine can be woken" takes Wake-on-LAN away from the machine; a machine that has none
  gets it with a MAC address and a sender. **Every change to Wake-on-LAN asks you to confirm it**, also right
  after you confirmed something else: a wake packet for a MAC address of your choice is something the panel's
  buttons could not send before. (The owner of a relay can also pin the addresses it wakes on the machine:
  `wol.allowed_macs` in the agent's config.)

  **Remove** of a host that was chosen here as the sender for other machines takes the whole Wake-on-LAN
  change of those machines out with it, never half of it: "these MAC addresses, through that sender" was one
  decision, and without its sender config.yaml's Wake-on-LAN counts for the machine again. The Remove dialog
  names the machines before you confirm, the answer says it again, and the audit log (`host.options` and
  `host.remove`) and the panel's log (one WARN for each machine) have it.
* **Only shown, never changed here:** where a wake packet is sent to (`broadcast:`) and its password
  (`password_env:`). The first is an address an agent sends packets to, the second names a secret of the
  panel's environment: neither can be set from a browser. For a machine whose `wol:` has one of them, the
  sender is shown and cannot be changed either, because the address and the password were written for that
  sender; the dialog says "Sent by NAS to 192.0.2.255: set in config.yaml." The name of the password's
  variable is not shown.
* **config.yaml stays the base** here too: a changed value is used instead of config.yaml's until **Reset**
  (the name; the Wake-on-LAN details as a whole), and config.yaml's own value typed back is the same as
  Reset. Name and Wake-on-LAN count at once, without a poll or a restart.
* **A change that cannot be used is not used.** When the sender you chose is no longer set up to send wake
  packets (it was removed, or paired again without that option), or config.yaml got a target address for the
  machine since, the Wake-on-LAN details of config.yaml count as they are, the log has one warning, the
  dialog says "What was changed here is not used: ..." and `fairy admin config check` has a WARN.
* **A Proxmox node with an agent** keeps its name and its Wake-on-LAN details under either of its two ids.
* **Remove** of a host takes them with it, and with them the choice of that host as the sender of another
  machine's wake packet. What is kept for a machine that is gone is counted with the other changes "about
  machines that are gone".

#### The machine's own run timings

Between "Wake-on-LAN" and the links the dialog has the group **Run timings**: the two timings of
["Update unpowered hosts"](#update-unpowered-hosts) that one machine can have of its own.

| In the dialog | What it is | config.yaml | Range |
|---|---|---|---|
| **Counts as off after** | this machine counts as off after this long without an answer | `off_after_s` in the `wake_update:` block of its `systems:` entry | 300 to 3600 s |
| **Shutdown countdown** | the countdown of the shutdown a run asks this machine for | `shutdown_delay_s` there | 10 to 3600 s |

* Each is a number of seconds with its reading next to it ("360 s = 6 minutes"), and says where it comes
  from: **from config.yaml** (the machine's own block), **from Run timings** (the machine has none of its
  own and follows the panel's timing, which [Run timings](#update-unpowered-hosts) on the Updates page
  changes), or **changed here** with **Reset**.
* **What is changed here lies over what counts for the machine anyway**, and is kept next to its name
  (`state.json`, `host_options`, `hosts`, `<id>`, `wake_update`). The number you save is the number that
  counts for this machine afterwards. A value that counts anyway (the block's, or the panel's where the
  machine has no block) is not stored: typing it is the same as Reset, and the machine then follows
  config.yaml or Run timings again, also when those are changed later. config.yaml is not written.
  A value changed here goes on counting when config.yaml gets a higher one for the machine later: the
  panel then says so once in its log when it starts (a WARN with the machine and both numbers).
* **The ranges are config.yaml's**, checked before you are asked to confirm anything. Nothing below 300 s
  or below 10 s can be typed, stored, or come into force through a `state.json` edited by hand: such a
  value is ignored with a warning in the log and a WARN of `fairy admin config check`, and what counts
  without it counts.
* **Every change of the two asks you to confirm it's you, by itself**, also right after you confirmed
  something else, and also a longer countdown and a Reset. The confirmation lists the change and, under a
  change of "Counts as off after" and under a shorter countdown, what it means for this machine: "If PC-A
  is silent for longer than 6 minutes, it counts as off. If it was restarting and comes up during a run,
  the run can switch it off after its update." A machine that restarts is silent too: with a time shorter
  than its restart takes, a run can take it for a machine it woke, and such a machine is switched off
  after its update. (One that was only out of reach or asleep is left on.) 15 minutes is the safe
  value.
* **A change counts from the next run.** A run that is going keeps the two numbers it took for the machine
  when it started; the answer of the save says so, and the audit entry names the run. A start that waits
  for your passkey is for the timings its dialog showed: when a listed machine's own timing is changed in
  between, nothing is started and you press the button again.
* A machine that checks passkey approvals itself takes a countdown of at most 10 minutes in a run. A
  longer one can be saved here, as in config.yaml; the start of a run with that machine then says so and
  starts nothing. The dialog says it too, in one line under the two fields, while the countdown of such
  a machine is above 10 minutes: "This machine checks passkey approvals itself. A run that wakes it does
  not start while this countdown is above 10 minutes."
* A Proxmox node with an agent keeps the two under either of its ids. **Remove** of the host takes them
  with it. Remove of **another** host that was the sender of this machine's wake packets takes this
  machine's Wake-on-LAN change out and leaves its run timings and its name as they are.
* The audit entry (`host.options`) has each timing with its old and its new value and where each came
  from. `fairy admin config check` lists them in the host's line ("wake_update.off_after_s 360
  (config.yaml: 600)"), says in the line of the machine's `systems:` entry which key is not in force, and
  makes its notes (a time below 900 s, a countdown that is also one of the Power menu) from the value in
  force. API tokens cannot change them.

**Never editable here**, whatever is sent: `id`, `url`, `token_env`, `control_token_env`, `verify_tls`, `node`,
`links_to`, `fan_control`, `power_control`, `self_update`, `wol_relay`, `owner`, and of a `wol:` its
`broadcast` and `password_env`. They say where an agent is, which secret it gets, what the panel may do to a
machine and where packets are sent: a stolen admin session must not be able to send a token or a secret to
another address, switch on power control, or make a machine send packets to an address of its choice. Those
stay in config.yaml or on the machine (Add host, Re-pair).

API: `GET` and `PUT /api/admin/hosts/{id}/options`. For the machine itself the request takes `"name": "Den"`,
`"site": "Home"` (`""`: the default), `"wol": {"macs": ["aa:bb:cc:dd:ee:ff"], "relay": "nas-agent", "port": 9}`
or `"wol": {"off": true}`, `"wake_update": {"off_after_s": 600, "shutdown_delay_s": 30}` (one of the two is
enough), and `{"field": "name"}` / `{"field": "wol"}` / `{"field": "off_after_s"}` /
`{"field": "shutdown_delay_s"}` in `reset`; the answer has them under `"host"`, each with where its value
comes from. For the links, the request names only what changes:
`{"ups": [{"id": "nas-agent/rack", "on": true}], "plugs": [{"id": "nas-agent/pc-plug", "linked": true,
"in_total": false}], "reset": [{"id": "nas-agent/desk", "field": "ups"}], "leftovers": true,
"unrelayed": [{"id": "nas-agent/attic", "kind": "ups"}]}` (`field`: `ups`, `plugs` or `total`; a reset is
about that one line of this machine; `leftovers` removes the changes about machines that are gone;
`unrelayed` removes the changes about the named devices, `kind` `ups` or `plug`, each only if its machine
does not relay it right now). Any other field, and a field under another spelling (`"On"` for `"on"`, also inside an
entry), is refused (422); so is a request that says nothing or names a line twice, before any confirmation
is asked for. Who may is checked before the request is looked at: only an admin's browser session gets such
an answer about what was sent.

### Notifications

The bell (top bar) and **Notifications** (sidebar): what changed, newest first. Events are made on state
*changes* only: a host offline (after 30 s) and back, unstable (6 changes in 10 minutes: one warning, then quiet),
"off (shut down from the panel)" or "asleep (sent to sleep from the panel)" instead of an alert when the panel
did it, a temperature over 85 °C (for
10 s) and back under 80 °C, UPS on battery / low battery / back on mains / connection lost, power actions,
agent and panel updates, Add host results. Filters (severity, type, host, unread), mark read, mark all read,
dismiss, per user. "Critical" in the list and its filter is what it is for the pop-ups below: an event that
starts an alert, or one of severity critical; each person sees the hosts and UPSes of their sites (events without a host are for admins).
Kept in `<data_dir>/notifications.json` for 30 days (at most 2000). The Overview shows one line, "N active
alerts", for alerts whose condition still holds. Warnings and critical events also go to `FAIRY_NOTIFY_URL`
(ntfy or Discord) when it is set.

**Pop-ups.** A critical event that is made while a page of the panel is open also shows in the lower right
corner (a strip at the bottom on a phone) for 5 seconds and then goes away. It stays in the list and the bell;
nothing is marked as read. "Critical" here is: a host goes offline, a temperature passes its limit, a UPS goes
on battery, runs low or cannot be reached (the events the Overview counts as active alerts, and severity
"critical"). Nothing from before the page was opened is shown. At most three show at a time; more wait, and
more than five waiting become one "N more" pop-up that leads to Notifications. Pointing at a pop-up or having
the keyboard focus in it stops its time, × closes it, Escape closes the newest, a click opens the host's page.
Per user, in **Settings**, "Pop-ups": on or off, 3 to 30 seconds, "Critical only" or "Critical and warnings"
(also a failed update, an unstable host, a failed Add host, a UPS overload), and **Show a test pop-up**, which
shows a sample in that browser and makes no notification. The stream carries them as `notes_new`.

What one machine reports again and again is counted, not repeated: a temperature that goes over the limit and
back, an agent that reports another version, a failed update. Per host there is one such event in 10 minutes,
its text ends in "(x7)", and it is pushed once. The list still ends in the state the host is in: a temperature
alarm that came back holds again. One source (a host, a Proxmox API with all its nodes, a UPS source) holds at
most a quarter of the list and gets at most 5 push messages a minute; the sixth is one line that says so, and
the next message of that source says how many were left out. Everything is on the page either way. When the
list is full, the source with the most entries gives up its own, so a standing alarm of another host stays.

### Sessions

**Sessions** in the menu (top right) shows where you are signed in: one line per browser, with the browser
and system ("Firefox on Windows"), the address, when it signed in and when it was last used. The line marked
**This session** is the window you are looking at. **Sign out** ends one of the other sessions, **Sign out
everywhere else** all of them; the browser that was signed out shows the sign-in page within a few seconds.
Admins also see "Everyone's sessions" and can sign any of them out; each line there has the account's user
name and its id. Viewers have the page for their own sessions. A person who is waiting for access does not
have it.

* Signing another session out asks "Confirm it's you" every time, also seconds after an earlier
  confirmation. So somebody who got hold of a copy of your session cookie cannot sign you out and stay in.
  The session you are using is ended with **Sign out** in the menu.
* A copy of your cookie is not a line of its own: it is the same session as the browser it was taken from.
  It shows under the address of that line as "also used from ...". A phone or laptop that changes networks
  shows the same. If such an address is not yours: confirm any action (that gives your session a new id, and
  every older copy stops working), or sign out and in again.
* Sessions end by themselves: 4 hours after the last use and 1 day after the sign-in, unless config.yaml
  says otherwise (`session_idle_timeout`, `session_max_age`).
* The address is the one in the audit log: the visitor's own when nginx is set up as below
  (`trusted_proxies`), nginx's otherwise. No location is looked up. "Unknown browser" and "unknown" stand for
  what was not recorded: a session from before this page, until it is used again.
* Every sign-out from this page is in the audit log (`sessions.revoke`, `sessions.revoke_others`).
  `fairy admin sessions list | revoke | revoke-all` on the panel host work as before. The list shows the
  sign-in and the last use the way this page does, and marks an entry whose session has ended by age or
  idleness as "ended" (the file keeps such an entry for up to 30 days; this page leaves it out).

### How the panel names a person

Wherever the panel says who did something, it says the **user name** of that person's account: the name the
account has in Pocket ID (the claim `preferred_username`, from the ID token, or from Pocket ID's userinfo
when the ID token has none), not the e-mail address and not the name of the person. That is "Added ... by" on a machine's page, who started or cancelled a run, who asked for a
countdown, who changed a name or a timing in Edit host, who put a machine id on record, the people on a
machine's list of approvers, the Sessions page, the menu at the top right, every sentence in Notifications,
what a machine is told about who asked (its agent shows that on the machine and writes it to its log), and
the messages to ntfy or Discord.

* **The address and the name are in two places only**, both for admins in a browser: the **Users** page and
  the **Audit** log. There they are drawn as dots. A click (or Tab and Enter) on the dots shows that one value; a second
  click hides it, and so does opening the page again or loading its list again. Until it is clicked the
  value is not in the page at all, so copying the row copies dots, and nothing shows when you point at it.
  Your own address is in your menu, the same way.
* **The Audit log keeps everything it had**: an entry's `actor` is the address, as before, next to the
  account id; new entries also have the user name. The page shows the user name first and the entry's own
  text behind dots. The filter finds an entry by a user name, also an entry from before build 17, and by
  the address it was written with (it finds it; it does not show it). An API token with the control scope
  reads the entries as before, as they were written: with the address in `actor`, and with the address or
  the name of an account in the `target` and the details of an entry that is about that account (a role
  that was changed, a removal). No entry is rewritten or cut for a token, old or new. Only the list of
  every account's address and name that the page needs for its dots is not sent to a token.
* **Entries from before build 17** were stored with the address: who added a host, who changed a timing,
  who started a run, a sentence in Notifications. Nothing is rewritten. Where such an entry is shown, the
  panel looks the address up among its accounts and shows that account's user name. That needs exactly one
  account with that address: when two accounts give the same address, or the account was removed, the place
  says `(address hidden)`. In a sentence the address of a known account is replaced whatever it looks like
  (`ops@corp` of a provider inside a network too); any other text is taken for an address when it looks like
  one (`name@domain.tld`). The *name* of an account that has no address (the only accounts an older version
  named by their name) is replaced where the sentence says who did it, after `by` and in `the run <who>
  started`, and nowhere else: a name that is an ordinary word (`off`) stays a word in every other place. A
  text that is what an account with a role is shown by now is that account's, whatever else it could be.
* **A record keeps the user name, not the account.** "Added ... by", who changed a line in Edit host or a
  run timing and who put a machine id on record keep the user name the account had then, and no account
  id. When that account is removed and another account takes the same user name later, the record reads as
  the new account's. The Audit log is the record of who it was: every such change has an entry there with
  the account id. And a record an older version wrote by the *name* of an account that had no address
  (the only accounts it named so) still shows that name after the account was removed: the panel can hide
  a text only while it knows whose it is. An account that was set back to "No access (waiting)" is still
  known: its name stays hidden in what it wrote while it had its role, as for an account with a role
  (below).
* **An account without a user name** shows as `(address hidden)` (or `(name hidden)` when it has no
  address), not as its address. The panel learns the user name at a sign-in. A session that was open during
  the update has it in its cookie and hands it over with its first request, so in practice everybody who was
  signed in is named at once. On the Users page such an account reads "no user name yet".
* **A user name is what the account says**, like the name and the address: the owner of an account may be
  able to change it in Pocket ID. Only the account id cannot be chosen, and nothing in the panel decides by a
  user name: not who may sign in, not a role, not a site. It is kept without the characters that draw
  nothing (a zero width space, a soft hyphen, a variation selector, a Hangul filler, the Braille blank) and
  with one plain space wherever it has spaces, of any kind and number. That takes away the differences
  nobody can see. It does not make names that look alike the same name: a letter of another alphabet that
  looks like a Latin one (a Cyrillic `р` for `p`), a wide letter, and a letter written as two characters
  (`e` and an accent) make another user name, and both are shown plain. The account id tells such accounts
  apart: it is on the Users page, under every entry of the Audit page and in the confirmation of a change.
* **Two accounts with the same user name.** Two user names are the same when they differ only in the case
  of their letters (and in what is removed above). One account is then shown by the plain name: an admin
  before a viewer, a viewer before an account that waits for access, and among those the one that has
  had the name longest (the panel keeps since when; for a user name from before it kept that, the day the
  account was first seen), then the one with the smaller account id. Every other one is shown by the name
  with the start of its account id, `Juniper · id 3f6c1d`, in every place. So an account without any
  access cannot take an admin's plain name, and a viewer cannot take it by signing in before the admin. (An
  account can still call itself by a name that looks like the admin's and is another name: above.) The
  Users page says "same user name as id ..." on both rows, and the Audit page shows the account id under
  every entry, as always. Only
  user names count for this: an account whose *name* or *address* is somebody's user name changes nothing
  for that person, and nothing about how that person's records read. Three user names are not shown at
  all, and the Users page says which: one that is the account's own e-mail address, one that is written
  like an address and is another account's, and one that is another account's id.
* **An account that only waits for access takes part in nothing.** That is an account that signed in and
  was never given a role. No record and no sentence is read as
  its name, its address or its user name, whatever it calls itself, and what a machine says about who asked
  is never read as such an account. It wrote no record: it cannot do anything in the panel. So it cannot
  make a record of another account read differently either (an account without an address that called
  itself by an admin's user name, or by a word such as "off", could). Its address (a text with an `@`) is
  still hidden wherever it stands, like every address.
  An account that had a role and was set back to "No access (waiting)", on the Users page or with `fairy
  admin users`, is not one of these: it may have written records while it had its role, so stored text is
  read for it as for an account with a role, and its name and its address stay hidden there. The panel
  tells the two apart by `via` in `users.json` (the small line under "Last seen" on the Users page): "first
  sign-in" for an account that was never given a role, "panel by ..." or "cli by ..." once somebody changed
  its role. An account that was removed and signs in again is a new account, "first sign-in".
* **A user name written like one of the panel's own texts** is never shown plain: one with a `·` (the mark
  before an account id), one with a bracket (`ci (token, owner Juniper)` is the text of an API token, `root
  (cli)` of the command line), and the words `root`, `fairy`, `unknown`, `system`, `address hidden`, `name
  hidden`, `this account`, `the account` and `this user` in any case of their letters. Such an account is
  always shown by its user name with the start of its own account id behind it, and its row on the Users
  page says why. So what an account is shown by is never the text of another account, of a token or of
  the panel. (The command line names itself by the operating system's user that ran it, and of those only
  `root` is kept.)
* **What a machine says about a person is not looked up.** The "requested by" of a countdown is what the
  machine's agent answers, and whoever runs that agent can make it answer anything. It is shown when it is
  what the panel shows an account by; any other text is `(address hidden)` when it has an `@`, else
  `(name hidden)`. (So a countdown that build 16 started and that still runs during the update, and one an
  API token started, read `(address hidden)` or `(name hidden)` for the time they have left; the Audit log
  says who it was.) In the same way an address inside a notification this build makes, in a part a machine
  supplied (the message of a failed agent update, the name of a socket), is hidden and never turned into a
  user name: in the list, on the stream, and in what is sent to ntfy or Discord, where the outcome and the
  details of an audited action are such a part too. Only a sentence an older version stored still has its
  address turned into the user name.
* `fairy admin users list`, `fairy admin sessions list` and `fairy admin audit tail` on the panel host
  print the address, as before: they are the admin's own terminal.

### Custom logo

Copy your image to `/etc/fairy/logo.png` (PNG, JPEG, WebP or GIF, at most 1 MiB; SVG is refused because it can
carry script; make it readable by the service, e.g. `0644`), set `branding: {logo: /etc/fairy/logo.png}` in
config.yaml and restart Fairy. It replaces the built-in logo in the sidebar and on the sign-in and waiting
pages, and becomes the favicon. The logo is checked by its first bytes only (they must be those of a PNG,
JPEG, WebP or GIF): it is your own file, and it is not read to its end like the sign-in wallpaper below. A
missing or invalid file only logs a warning. To try one first:
`fairy serve --demo --logo C:\path\to\logo.png` (Windows) or `fairy serve --demo --logo ./logo.png`.
The file is read once at start (path from the config only) and served at `/branding/logo` without sign-in (204, no content, when no logo is set).

### Sign-in wallpaper

An admin can put a picture behind the sign-in page: **Settings**, "Sign-in page", **Upload picture** (PNG,
JPEG or WebP, at most 8 MiB) and **Remove picture**. The sign-in page and "Waiting for access" show it over the
whole window, with the name, the message and the button in a strip along the bottom; without a picture the
page is black, with the same strip.

* The picture is **public**. The sign-in page comes before any sign-in, so everyone who can open the panel's
  address can load it (`GET /branding/wallpaper`, like the logo). Use one that may be seen.
* It is always a file the panel keeps (`<data_dir>/backgrounds/signin-wallpaper`, mode `0600`), never an
  address on another site: the sign-in page loads nothing from elsewhere. What the file is called does not
  matter; its content decides, and SVG, GIF, HTML and everything else is refused. The file has to be a whole
  picture of its type (its parts are read up to its end mark and its checksums checked, without unpacking
  it), not only a file that begins like one; the same holds for a background a user uploads. A JPEG may have
  more data after its end mark (cameras write some there): the panel stores and serves that as it came.
* A picture may have at most 8192 pixels a side and 40 megapixels, whatever its file size: a browser needs
  four bytes of memory for every pixel, and a 76 kB file can state 20000 x 20000. A larger one is refused
  with its size in the message; the same holds for a background a user uploads (GIF and AVIF there too: for
  a GIF every image in the file counts, not only its header, and for an AVIF the size its items or tracks
  state; a file that states none where a decoder reads it is refused). A picture that was stored
  before this limit is kept and shown, and the panel's log says so once at start: replace it with a smaller
  one.
* Your own background (the block above it in Settings) is separate: per account, shown only to you after
  the sign-in.
* Only admins can change it, from a browser session, and a change asks for "Confirm it's you" like the
  other admin actions (the same window, `step_up_window_s`; with `step_up_per_action: true` every time): the
  picture is what everyone sees before any sign-in. An upload outside the window is checked first (a file
  the panel will not take is refused at once), then the picture waits in the panel's memory for up to 3
  minutes and is stored right after the sign-in. Your own background never asks. Setting and removing the
  sign-in picture are in the audit log (`settings.signin_wallpaper_upload`,
  `settings.signin_wallpaper_delete`; the Audit page's "Settings" filter).
* Behind nginx the upload needs the exception the background upload has: `client_max_body_size 9m` for
  `/api/admin/signin-wallpaper` (`deploy/nginx.example.conf`). Without it nginx refuses a file over 128 KiB,
  and the Settings page says so.

### Behind nginx in another container (and Cloudflare)

`deploy/nginx.example.conf` is a complete server block. In short:

* Fairy: `listen: <this LXC's LAN IP>:8080` and `trusted_proxies: ["<nginx IP>/32"]` in config.yaml; firewall
  port 8080 so only nginx reaches it (nftables in the LXC, or `IPAddressAllow=` in the unit). Fairy warns at
  start when it listens beyond loopback but trusts only loopback proxies.
* nginx: `set_real_ip_from <Cloudflare ranges>; real_ip_header CF-Connecting-IP;` and
  `proxy_set_header X-Forwarded-For $remote_addr;` (overwrite, not `$proxy_add_x_forwarded_for`). Fairy then
  takes the right-most X-Forwarded-For entry that is not a trusted proxy: the real visitor.
* `limit_req` on `/auth/` and `/api/`, buffering off for `/api/stream` (SSE), `client_max_body_size 128k`
  (9m for `/api/settings/background` and `/api/admin/signin-wallpaper`). Security headers are Fairy's: do not
  add them in nginx.
* The secrets file stays `0600 root:root`: systemd loads it (`EnvironmentFile=`), the unit passes
  `--env-file ""`. `/etc/fairy` itself is `0750 root:fairy` and `config.yaml` `0640 root:fairy`. Run the CLI as the service user: `sudo -u fairy fairy admin ...`. One exception: `sudo fairy admin config check` (as root; it only reads, and user `fairy` cannot read `fairy.env`).

## Upgrading to this release

From build 13. Nothing has to be converted, no file has to be deleted, and the update signs nobody out.
(From an older build: section 3 first. From build 14: `fairy update` is the whole of it. Build 14 already
refuses the file of step 1 and knows the keys of step 2, and build 15 has no new key and refuses no file
that build 14 started with. From build 15: the same. Build 16 has no new key in config.yaml and refuses no
config.yaml that build 15 started with; what is new is the list "Build 16:" in section 2. Build 17 refuses
no config.yaml that build 16 started with. It has two new keys in an agent's entry: `socket_links` and
`home_assistant_system` ([Switching a plug's sockets](#switching-a-plugs-sockets)). The file loads without
them, but without `home_assistant_system` the panel switches no socket of that agent, and a socket of a
powerbar without a `socket_links` line counts as linked to nothing, so "off" for it asks first. Build 16
refuses a config.yaml that has either
("field socket_links not found"), so write them only after the update; and a line of theirs that can never
work is refused by build 17 when it starts, so run `sudo fairy admin config check` before
`systemctl restart fairy`.)

### 1. The order

1. **The panel.** On the panel host, as root: `fairy update`. The program you run today does the update,
   and it has the new version check config.yaml before anything is replaced. One file that build 13
   started with is refused now: **two `systems:` entries with the same id**. Build 13 took the last of the
   two, whole, and said nothing (a second entry written for one more setting took the machine's
   Wake-on-LAN away). The update then ends with "the new version (...) refuses /etc/fairy/config.yaml:
   ... systems: two entries with the id pc-a: write everything for that machine into one entry ... Nothing
   was changed." Write the two entries as one and update again.
2. **Then the new config keys, then `systemctl restart fairy`.** Two keys are new, both optional:
   `wake_update.off_after_s` (after how long without any sign of life a machine counts as off for "Update
   unpowered hosts": 300 to 3600 seconds, 900 without the key, which is what it was) and a `wake_update:`
   block in a machine's `systems:` entry with its own `off_after_s` and `shutdown_delay_s`. Build 13
   refuses a config.yaml that has either ("field off_after_s not found in wake_update"), so write them
   only after the update. See [Update unpowered hosts](#update-unpowered-hosts).
3. **Then read the config check once**, as root: `sudo fairy admin config check`. Look for lines that say
   "the configuration does not say which node is the agent's": each names an agent on a Proxmox node, the
   row it is shown in and what to write in its entry (`links_to:`). It is a WARN line when a `systems:`
   entry is written for that node (the entry is not found for the agent while it is shown under its own
   id), a `note` line otherwise. A `note` line with "inferred from id_prefix" is the panel saying which
   node it worked out by itself: nothing to do when it is the right one.

Nothing has to be done on the agents: every agent build 13 worked with works with this panel. **Add host**
and **Re-pair** now install Fairy-agent v0.11.1-0.20261221194159-fe11832e9faa (build 27). Four things need a newer agent on the machine
that does them. Reading a plug through Home Assistant needs v0.8.0 or newer
([Plugs through Home Assistant](#plugs-through-home-assistant)), and v0.9.0 for the plug's volts, amperes
and kWh. A machine with its own check of approvals switched on is taken into a run of "Update unpowered
hosts" only with v0.9.0 or newer ([Machines with the check in a run](#machines-with-the-check-in-a-run));
with an older agent it stays out of runs, as in build 15. And the sockets of a plug are shown and switched
only with v0.10.0 or newer on the machine that reads the plug
([Switching a plug's sockets](#switching-a-plugs-sockets)). **Uninstall agent** needs v0.11.0 or newer, with
`uninstall.enabled: true` in that machine's own config.yaml; an older agent does not offer it.
The **Update panel** button's unit and `fairy.service` are as build 13 had them: no second run, nothing by
hand.

### 2. What you will notice afterwards

Build 14:

1. **Approvals** is new in the menu (admins): every machine with its check of approvals, which was a part
   of the Updates page. The check is turned on there and accepted in the machine's dialog (**Review** in
   its row), and that dialog now also works on the row of a Proxmox node. See
   [The check on the machine itself](#the-check-on-the-machine-itself).
2. **The Updates page** is a row of tiles (the agents, the panel, the latest release), one table of
   machines, and "Update unpowered hosts" folded under it: **Show the machines** opens it.
3. **Last seen.** A machine that is off when the panel starts is shown with the time it was last seen,
   not with "never". The times are kept in a new file in the data folder, `last-seen.json`; nothing but
   that line reads it.
4. **Update unpowered hosts** calls off only the countdown it started: a shutdown you ask for yourself on
   the machine's page with another countdown is left alone, and a machine the run lets go of during its
   countdown (it was paired again, or switched off for these runs) has that countdown called off first.
   One machine can have its own timings (step 2 above).
5. **Plugs.** The watts of a plug that an agent relays are on the row its machine is shown as, under
   either id of a Proxmox node with an agent, and a plug that cannot be read keeps its link and says why.

Build 15:

1. **Edit host** is new in the ⋯ menu of a host's page (admins). It changes three things about a machine:
   which UPS it is on, which plugs are its plugs, and which of those plugs are **not in total**. It never
   changes anything else, whatever is sent: not a host's address or its tokens, not its node, owner or
   site, and not what the panel may do to it (power control, fan control, updates, Wake-on-LAN relay).
   Those stay in config.yaml, on the machine (Add host, Re-pair) or on the Users page. See
   [Edit host](#edit-host).
2. **What you change there is not written into config.yaml.** It is kept in the panel's state file
   (`state.json`, under `host_options`) as one decision for each line you changed, and laid over
   config.yaml line by line until **Reset** on that line. Everything you did not change keeps following
   config.yaml, and `fairy admin config check` lists every changed line with what config.yaml says about
   it. Nothing is there until you use the dialog, and nothing has to be done for it at the update.
3. **A link also decides who can see a UPS or a plug**: someone who may see the machines of one site sees
   the devices that are linked to a machine of that site. The dialog says whose view a change moves before
   you save ("Viewers of Home will see UPS Rack UPS"). And **a UPS link never shuts a machine down**: it
   shows the UPS on the machine's row, and nothing acts on it.
4. **Update unpowered hosts**: a run whose shutdown request got no answer no longer takes a shutdown you
   asked for yourself, with another countdown, for its own. It goes on waiting for its own request and
   says so in the machine's history. (Before, when you took your shutdown back, the run ended with "Its
   shutdown was cancelled ... so it is ON", and its own request, arriving late, switched the machine off
   with nobody watching.)
5. **A host's tokens are sent only to the address they belong to.** When a host is removed or paired
   again, a request that was still to be made for the entry of before is not made at all ("this host's
   entry in the panel was removed or replaced: nothing was sent"). Up to build 14 a poll in that instant
   could carry the new token to the old address.
6. **Remove** of a host leaves no version and no last-seen time of it behind in the data folder. (A
   Remove in the instant of a poll's write could; after the next start of the panel a host added later
   under the same id was then shown with them until it answered.)
7. **Add host**: the dialog lists the hosts added there that are not what the panel polls right now, each
   with what is the matter. A host the panel left out when it started (its tokens file is damaged) has its
   **Re-pair** and **Remove** there; an Add under its name is refused and names those two (it used to be
   accepted, and took that host's place). An added host whose id config.yaml has too is polled as
   config.yaml's entry: **Remove the unused copy** takes only that copy away, and no longer the machine's
   model name and its switch for "Update unpowered hosts"; such a copy is not paired again.

Build 16:

1. **"Update unpowered hosts" takes machines that check approvals themselves**, when their agent is
   Fairy-agent v0.9.0 or newer (with an older one the machine's row says "needs Fairy-agent v0.9.0 or newer
   to be in a run"). A run with such machines takes two passkeys. The first is the one at the start, as
   always. A machine the run wakes is then *armed*: it switches itself off again by itself, with a notice
   of 2 minutes on its screen, unless a second passkey confirms. When the woken machines are up, a strip on
   every page says **Your passkey is needed**, with the names and the time left
   (`approval.run_approval_wait_s`: 600 seconds without the key, it was 900 and nothing used it; a number
   you wrote there counts). One click and one passkey confirm all machines that wait, and only then does
   the run send their update and their shutdown. Nobody confirms: not confirmed, not updated, and an armed
   machine switches itself off again. **Keep on** calls that off: it is in the machine's row of the run on
   the Updates page and, once nobody is asked any more, in a strip on every page. The shutdown countdown
   of such a machine is at most 10 minutes in a run that wakes it: with a longer one the start starts
   nothing and its message names where the number comes from (config.yaml, Run timings or Edit host), and
   those two dialogs say it in one line under their fields while it is so. Machines without the check are
   in the same run as they always were. See
   [Machines with the check in a run](#machines-with-the-check-in-a-run).
2. **Run timings in the browser.** The Updates page has the button **Run timings**, next to the start
   button of "Update unpowered hosts" (admins): the six timings of a run, each with where its value comes
   from. What you change there is kept by the panel (`state.json`, `run_timings`) and used instead of
   config.yaml's value until **Reset**; config.yaml is not written. Three changes ask you to confirm it's
   you by themselves, also right after another confirmation: "Counts as off after" every time it is
   changed, "Wait for a woken machine" when it gets longer, "Shutdown countdown" when it gets shorter.
   "Counts as off after" is the time after which a silent machine counts as off: a machine that was
   restarting for longer than that and comes up while a run waits for it looks like one the run woke, and
   the run can switch it off after its update (one that was only out of reach or asleep is left on). A
   change counts from the next run; a run that is going keeps the numbers it started with. And **a run
   uses the timings its start dialog showed**: when a timing was changed while the dialog was open,
   nothing is started and nobody is asked to confirm ("The run timings are not the ones this dialog
   showed any more ..."; the API answers 409), and the same when one is changed between your click on
   Start and your passkey. Open the dialog again. "Confirm it's you" of a start that wakes a machine names
   the two timings that decide what is switched off ("A machine counts as off after 15 minutes without an
   answer; shutdown countdown 2 minutes"); a start that only updates machines that are on has no such
   line, because it switches nothing off. See [Update unpowered hosts](#update-unpowered-hosts).
3. **Edit host changes the machine itself too**: its **name**, its **site** and its **Wake-on-LAN** (the
   MAC addresses, which machine sends the wake packet, the port; or no Wake-on-LAN at all). A name and
   Wake-on-LAN details are kept in `state.json` (`host_options`, `hosts`) and used instead of
   config.yaml's until **Reset**; the site is the Users page's setting, changed from one more place. Every
   change to Wake-on-LAN asks you to confirm it by itself. And what you confirm is what is saved: when
   somebody else changes the host, or a setting its values come from, between your Save and your
   confirmation, nothing is saved ("This host, or a setting its values come from, was changed by somebody
   else after you pressed Save ..."; the API answers 409), and you open Edit host again. Still never
   changed there, whatever is sent: a
   host's address and its tokens, its node and owner, what the panel may do to it (power control, fan
   control, self-update, sending wake packets), and of a Wake-on-LAN the address its packets go to and its
   password. Those stay in config.yaml or on the machine (Add host, Re-pair). (Point 1 of build 15 above
   says "not its ... site": that was build 15.) See
   [The machine itself: name, site, Wake-on-LAN](#the-machine-itself-name-site-wake-on-lan).
4. **A machine's own run timings in Edit host.** The dialog's group **Run timings** has the two timings one
   machine can have of its own, "Counts as off after" and "Shutdown countdown": what was a `wake_update:`
   block in the machine's `systems:` entry only (build 14). What is changed there lies over the block, or
   over the panel's timing where the machine has no block, until **Reset**. Every change of the two asks
   you to confirm it's you, by itself. A number changed there goes on counting when config.yaml gets a
   higher one for the machine later: the panel then says so once in its log when it starts (a WARN with
   the machine, both numbers and "press Reset in Edit host"). See
   [The machine's own run timings](#the-machines-own-run-timings).
5. **Last 24 hours.** Every power source has a graph of its last day: on the **Power** page, click the
   source's row (or the small chart at its end); on a machine's page it is in the **Power** box, on the
   line of each plug that is linked to the machine. Watts, a point a minute, with the day's average, lowest
   and highest and the energy. The volts, amperes and kWh a device reports are in the graph and in the
   machine's Power box, next to the watts. The day is kept in a new file in the data folder,
   `power-day.json`, written every five minutes and when the panel stops: the graph is still there after a
   restart or an update, with a gap for the time between. There is nothing to set and no key in
   config.yaml, and an older build leaves the file alone. **Re-pair** keeps the graphs of the plugs a host
   relays, **Remove** empties them, also for a host the panel is not polling right now (one it left out
   at its start), and a host added with **Add host** starts with empty graphs whatever was still kept
   under its id. See [Last 24 hours](#last-24-hours).
6. **The report of a run no longer says "switched off again" of a machine that answered after its
   countdown** (builds 12 to 15 could, and the machine was on). It happened when the run saw its shutdown
   countdown, the countdown did not switch the machine off (it was called off at the machine while the
   panel could not reach it, or the shutdown did not happen), the machine answered once more after the
   countdown's time with no shutdown pending, and the link then dropped within the 5 minutes the run
   still watches: that silence was read as the machine going off. The report now says "Its agent still
   answered at HH:MM, after its countdown's time, with no
   shutdown pending ... It does not answer now: not known whether it is on". A machine that takes longer
   than a minute from its countdown's time to go down, and answers until then, gets the same report (the
   sentence names that too: the run cannot tell the two apart). A machine that stops answering at its
   countdown's time, with no answer after it, is off as before. That is all "switched off again" and "It
   switched itself off again" mean: no answer after the countdown's time. A machine that is restarted just
   as its countdown ends, or whose shutdown was stopped at the machine itself and whose link drops (or that
   goes to sleep) in the minute after the countdown's time, gives the same silence and can still be
   reported as off while it is on. The report is not corrected afterwards, and nothing is sent to a machine
   because of it. See "The report says what the run saw" in
   [Update unpowered hosts](#update-unpowered-hosts).

Build 17:

1. **A plug's sockets can be switched**, one at a time, by an admin with a passkey: the Power page has the
   sockets of a plug under its name, with a small switch where the machine that reads the plug allows it.
   Nothing changes until switching is turned on in that agent's own config.yaml (Fairy-agent v0.10.0 or
   newer, `home_assistant: switching: true`); until then, and for everybody who is no admin, the sockets
   are dots that show on or off. Every switch, on and off, asks for a passkey that the machine checks
   itself. "Off" for a socket with a running machine on it is refused first ("PC-B is still running"),
   with **Cut power anyway** behind the machine's typed name, and "off" for a socket the panel knows
   nothing about asks first too. See
   [Switching a plug's sockets](#switching-a-plugs-sockets).
2. **Two new keys in an agent's entry of config.yaml**: `home_assistant_system` (the machine Home
   Assistant runs on) and `socket_links` (which machine hangs on which socket of a powerbar). The panel
   switches no socket of an agent until its entry has `home_assistant_system`. With the two the panel
   names the machine in the passkey dialog, asks before the power of a machine is cut that runs or may,
   and locks the sockets of the machine that reads the plugs, of Home Assistant's machine and of its own.
   They are read from config.yaml only: Edit host does not have them yet, so the sockets of a host added
   with Add host cannot be switched from the panel yet.
3. **The audit log has `plug.switch`** for every attempt to switch a socket, also the refused ones; the
   Audit page's filter has **Plugs**.
4. **A change saved right after another change of the same file is seen.** It could stay unseen by the
   panel until the next change or a restart, on machines whose file times move in steps (Linux before
   6.13, and newer ones when the data folder is on a file system without fine-grained times): a host's
   name or site, the run timings, a session that was ended. The panel now reads what it wrote, and sees a
   file another process replaced.
5. **People are shown by their user name**, not by their e-mail address or their name: "Added ... by",
   who started a run, who asked for a countdown, the Sessions page, the menu, the notifications, and what
   a machine and ntfy or Discord are told. Everybody who is signed in during the update is named by the
   user name with their first request after it, everybody else after their next sign-in; until then their
   entries read `(address hidden)`. Entries from before the update are shown with the user name too, as
   long as the account is still on the Users page; none of them is rewritten. The address and the name are
   still there for admins, as dots until they are clicked: on the **Users** page and in the **Audit** log
   (whose entries keep the address, and whose filter still finds it), and your own address in your menu.
   They are also still in the files of the data folder and in the output of `fairy admin` on the panel
   host. An account whose Pocket ID user name is its e-mail address has no user name for the panel. Of two
   accounts with the same user name one is shown by the plain name and the other with the start of its
   account id. Check once after the update that `/api/me` in a signed-in browser has a `preferred_username`:
   Pocket ID may send it in the ID token or in userinfo, and the panel reads both; when neither has it (the
   client lacks the scope `profile`), everybody stays `(address hidden)`. See
   [How the panel names a person](#how-the-panel-names-a-person). Going back to build 16 works: it reads
   `users.json` and `notifications.json` as before and leaves out what it does not know when it next writes
   them (the user names and since when an account has its own; the note that a notification was written
   with user names), and it shows a user name wherever build 17 stored one.

### 3. From a build older than 13

`fairy update` installs this release in one go. What the releases in between asked for still has to be
done; the whole of it is in the README of build 12, in its section of this name (also what must be true
of the state files before the update: none of 0 bytes, none a symbolic link). In short:

* **The two session settings**, before the update (from build 11 or older). When config.yaml sets neither
  `session_max_age` nor `session_idle_timeout`, a sign-in now ends after one day, and after four hours in
  which nobody used the page. A config.yaml with only `session_idle_timeout`, and more than one day in it,
  does not start any more ("session_idle_timeout (2d) must not be longer than session_max_age (1d)"): add
  a `session_max_age` that is at least as long first. The `fairy update` of build 11 and older does not
  check config.yaml with the new version, and a panel that does not start is rolled back.
* **New blocks only after the update**: `wake_update:` and `approval:` are refused by build 11 ("field
  wake_update not found"). Update, write them, `systemctl restart fairy`.
* **Then `fairy update` once more**, as root, and answer yes to "Set up the Update panel button now" (from
  build 11 or older). The first run was done by the program you had, and it wrote its own, older
  `fairy-panel-update.service` with a time limit of 10 minutes (`TimeoutStartSec=600`). This release's
  unit has 18 minutes, which the **Update panel** button's run is planned for. The second run says "its
  files are older than this version" and writes the new unit after the yes.
* **Behind nginx**, for the picture of the sign-in page: `client_max_body_size 9m` for
  `/api/admin/signin-wallpaper`, as in `deploy/nginx.example.conf`. See
  [Sign-in wallpaper](#sign-in-wallpaper).

### 4. One step by hand: the memory limit (only an install made before build 11)

`fairy update` replaces the program, never `fairy.service`. An install made before build 11 has no memory
limit, unless it was added since. Check: `systemctl show fairy -p MemoryMax` (536870912 means 512M:
nothing to do). Otherwise add it once:

1. `sudo systemctl edit fairy`
2. Write these two lines, then save:

   ```
   [Service]
   MemoryMax=512M
   ```
3. `sudo systemctl restart fairy`
4. Check again with the command above.

Going back to the older panel: the update kept the program it replaced as `/usr/local/bin/fairy.old`, until
the next update replaces that too. As root: `systemctl stop fairy`, `cp /usr/local/bin/fairy
/usr/local/bin/fairy.new` (to keep this one), `mv /usr/local/bin/fairy.old /usr/local/bin/fairy`,
`systemctl start fairy`. (`fairy update --force` is not the way: it installs the latest release again, not
the older one.) Build 13 reads the files this one writes (`users.json`, `notifications.json`,
`managed-hosts.yaml`, `machines.json`, `state.json`, `settings.json`, `sessions.json`, `wake-update.json`);
`last-seen.json` it does not know and leaves alone. It does not start when config.yaml has
`wake_update.off_after_s` or a `wake_update:` block in a `systems:` entry: take those out first. (They are
the two keys that are new in build 14.) Everything else is kept in both directions: custom model names, the
machines switched on for "Update unpowered hosts", the machines' records for the check of approvals, users,
tokens, sessions and the sign-in picture.
Build 14 starts with everything this release starts with, those two keys included. What was changed with
**Edit host** is kept when you go back to build 14 or build 13: neither knows `host_options` in
`state.json`, both show what config.yaml says, and both leave the key in the file as it is, also when they
save the file themselves. The changes count again after the next update to this release.
A name or Wake-on-LAN details changed in **Edit host** are one more key in that object (`host_options`,
`hosts`; new after build 15). Build 15 does not know it: it shows the names and uses the Wake-on-LAN of
config.yaml, says so once in its log and in `fairy admin config check` ("the key "hosts" is not one Fairy
writes: it is not used (and left in the file as it is)"), and leaves the key in the file, also when it saves a
change to the links. A site changed in the dialog is the Users page's setting and stays in every build.
A machine's own run timings changed in **Edit host** are in the same place, inside the machine's entry
(`host_options`, `hosts`, `<id>`, `wake_update`). An older panel runs with config.yaml's timings for the
machine and leaves them in the file, also when it saves another change about the same machine, or removes
the host that sends its wake packets. A panel that knows `hosts` and not yet these two says so once in its
log and in `fairy admin config check` ("host pc-a: "wake_update" cannot be set in the panel: it is not used
(and left in the file as it is)"); build 15 and older say it about `hosts` as a whole.
The same goes for the timings changed with **Run timings** (`run_timings` in `state.json`), back to build
15 or older: the older panel runs with config.yaml's timings, says nothing about the key and leaves it in
the file as it is; the changed timings count again after the next update. So before going back, look at
what is changed (`fairy admin config check` lists it, the dialog shows it): a "counts as off after" you
raised in the panel is config.yaml's again in the older panel.
`power-day.json` (the power sources' last 24 hours) is known to no build before the one that has the graph:
build 15, 14 and 13 leave it alone, there is nothing to take out of config.yaml for it, and the graphs go on
from it after the next update if that is within a day.
Going back further than build 13 (the README of build 13 has the whole of it): a panel older than build 12
does not start when config.yaml has a `wake_update:` block: take the block out first. The same goes for an
`approval:` block ("field approval not found"). It does not know `machines.json` and leaves it alone; a
machine with the check on still refuses what comes without an approval, so that panel cannot change its
fans, switch it off or update it until the check is cleared on the machine
(`fairy-agent helper-trust clear`). A panel older than build 11 also does not start with
`enroll: {allow_non_tailscale: ...}`, `step_up_per_action`, or a text such as `4h` in the two session
settings: take those out as well (write the session settings as whole seconds). And a panel older than
build 12 does not know the pop-up settings: when someone saves a setting there, that person's pop-up
settings (on or off, seconds, events) are the defaults again after the next update.

## Security model

* Pocket ID only (OIDC code flow + PKCE S256, nonce, state). No passwords anywhere. Pocket ID (allowed_groups /
  allowed_emails, matched only for a verified email) decides who may sign in; nothing else. That is looked at
  at every sign-in and every "Confirm it's you". When Pocket ID then says the account is not allowed (any
  more), all sessions of that account end on the panel at once (audit: `auth.login`, "denied: not in an
  allowed group", `sessions_revoked`). When the groups are not in the ID token the panel reads them from
  Pocket ID's userinfo; if that request fails, the sign-in fails with a page that says so and no session is
  ended (nothing was said about the account). From userinfo the panel takes the groups when the ID token has
  none, and with them a user name, name or e-mail address to show where the ID token has none. Userinfo is
  asked when the ID token lacks the groups (and the scope `groups` is asked for) or the user name (and the
  scope `profile` is). Asked for the user name alone, the user name is all that is taken from the answer,
  and a request that fails does not fail the sign-in (the account goes without a user name, and the log
  says so). The answer is read up to 1 MiB; a larger one is a request that failed.
  When a sign-in happened, whether an e-mail address
  is verified, the groups an ID token has, and everything else come from the signed ID token alone, and a
  userinfo answer about another account refuses the sign-in. Between two sign-ins the panel does not ask Pocket ID.
* No release has a way around that sign-in. The test build (`go build -tags fairytest`,
  [TESTING-LOCAL.md](TESTING-LOCAL.md)) has no sign-in, and so it is separate code that a build without the tag
  does not contain: a test of the normal build checks that, and the release workflow stops before signing if a
  built program says it is a test build. `fairy update` does not install one either: it reads the build tag
  out of the downloaded, verified file and stops before anything is replaced ("... was not installed: it is a
  test build ..."). A test build refuses to start unless it listens on loopback only, has
  no `oidc:` block and no session or OIDC secret, and its data folder is new or its own. It signs in only a
  browser that opens the address it prints at start, which carries a random start key (kept in its data
  folder, mode 0600); every other request gets 403. It also refuses a request for another host name or with a
  reverse proxy's usual headers, but those checks cannot see every proxy or port forward: a test build must
  never be put behind one, and the start key is the last line of defence if it is. (`fairy serve --demo`,
  simulated data on loopback only and only under the names 127.0.0.1, ::1 or localhost, is in every build.)
* The check on the machine itself (optional, per machine; "The check on the machine itself" above): a machine
  that has it on verifies a Pocket ID ID token itself before a fan, power or update action: signature against
  the key(s) it pinned, issuer, audience (the approval client, `approval.client_id`), a user on its own list, a passkey
  use that is seconds old, and a nonce that is a hash of its own one-time challenge and the exact request.
  The panel asks for that token in a round trip of its own (`/auth/approval/callback`, PKCE, the kept
  action's id as state) and checks it too, for the audit log and to fail early; the token is kept in memory
  with the one kept action, passed to the machines it was asked for, and never logged, stored or sent to the
  browser. An approval is not a sign-in: it opens no window and changes no session. Opening the address of
  an accepted approval a second time (a reload, the Back button) runs nothing and sets no cookie: for 2
  minutes the page says what came of the action (already sent; still on its way; or refused or ended with an
  error, with the details in the message on the panel's page and in the audit log), and never "nothing was
  done" for an action that was sent. Over the limit on sign-in attempts this address answers the same small
  page as the sign-in's, with the seconds to wait. The trust is set from
  the panel once, with a proof, and after that only on the machine. An approval names the machine it is for
  (the machine id in its trust file), and the panel makes it with the id it has on record for the host
  (`machines.json`), never with one a host answers with a challenge: a host that hands the panel's question
  on to another machine gets an approval that machine refuses. An id comes on record only when the panel
  issues it at Turn on or when an admin accepts it, never because a host shows it. A check that is on with
  no id on record, a changed id, one id on two hosts and a check that is gone stop every approval for the
  host until an admin accepts it (browser session only, "Confirm it's you", audited). In the panel, machine
  ids are shown to admins in a browser only, and the audit log has their first six characters. They are
  names, not secrets: the machines of one batch receive each other's ("Known limits" under "The check on
  the machine itself").
* Roles, managed in the panel (`users.json`, Users page or `fairy admin users|sites`), keyed by the OIDC subject:
  **admin** sees everything, may use control actions, the Audit and Users pages; **viewer** is read-only and sees
  only the systems, guests, power sources, UPSes (and their processes, sensors, history) of their sites;
  **pending** (first sign-in of anyone else) sees a "waiting for access" page and gets 403 from every data API.
  Filtering is server-side for every endpoint and the SSE stream (`internal/web/view.go`); hidden ids answer the
  same 404 as unknown ones; a viewer's summary counts, cluster totals and the Overview's all-hosts CPU / memory totals (`totals` in `/api/summary`) only add up what they can see.
* An account is its OIDC subject; the user name, the e-mail address and the name are only what the account
  says about itself. The panel names a person by the user name and shows the address and the name to admins
  only, on the Users page and in the audit log ([How the panel names a person](#how-the-panel-names-a-person));
  nothing is decided by the user name. The Users page
  and `fairy admin users list` mark an address "unverified" unless Pocket ID sent `email_verified: true` at that
  person's last sign-in (Pocket ID sends `false` until an administrator there marks the address as verified, the
  person confirms it by e-mail, or Pocket ID is set to treat every address as verified). An unverified address
  never finds an account (`fairy admin users ...`, the role API), and never matches `allowed_emails` or
  `bootstrap_admins`. Signing in and the role of an existing account do not depend on it.
* Sites: a host's site is the Users page's assignment, else `site:` in config.yaml (proxmox / agents / systems),
  else (guests) its node's site. Power sources and UPSes follow the hosts they are attached to unless assigned.
  No site = admins only.
* Bootstrap / upgrade: only while `users.json` has no admin at all, a user without a `users.json` entry who is in
  `oidc.control_groups` or whose **verified** email (`email_verified: true`) is in `oidc.bootstrap_admins` becomes
  admin at their first real sign-in (a fresh Pocket ID login; never from the
  groups cached in a session cookie, and never for someone an admin removed). After that the panel decides.
  Removing a user also ends their sessions and revokes their API tokens. The last admin cannot be demoted or removed (server-enforced; the CLI needs `--force`).
* Step-up: control actions need a sign-in from the last `step_up_window_s` (default 3 min); the re-login sends
  `max_age=0` (optionally `prompt=login`) and the callback requires a fresh `auth_time` (at most 2 min old).
  A missing `auth_time` never counts as fresh: the identity provider must send it (OIDC Core requires it when
  `max_age` is requested); otherwise step-up fails with a page that says so and control actions stay locked.
  The sign-in time is kept on the server (memory only, never in the cookie) and counts only for the browser and
  address that confirmed it: a copy of the session cookie used from anywhere else is asked to confirm, every
  step-up gives the session a new id (an older copy of the cookie is signed out), and after a panel restart the
  first control action asks again. `step_up_per_action: true` removes the window: every control action needs
  its own sign-in, which confirms exactly that one action.
* The action that waits for "Confirm it's you" is kept on the server (memory only, 3 minutes) and belongs to
  the browser and address that asked for it. It is kept only for the client the session was signed in or last
  confirmed from: the same cookie used from anywhere else is refused and nothing of it is kept. Only "Continue"
  in the dialog (a write with the CSRF header, from that same client) can have it run, for the one sign-in that
  follows, and only when that same client comes back from Pocket ID. No link can do that: opening
  `/auth/login` in any form runs nothing and throws the waiting action away. The dialog and the audit log
  (`auth.step_up`, fields `for` and `runs`) name the action in the panel's own words. What runs is the request
  as it was first routed (same route, same parameters, same body). It runs to its end also when the browser
  leaves in the middle (a reload, a broken connection), and it runs once. Opening the address of an accepted
  confirmation a second time (a reload, a lost answer) never hands out a session or a confirmation: a browser
  that already holds the new session is sent to its page again, and one that still holds the cookie from
  before gets a page that says what came of the action (already sent; refused and not carried out; ended with
  an error; or still on its way), and signs in again. The panel recognises such a
  repeat for 2 minutes (memory only) by the confirmation's state and code, the client's address and its
  browser; any other repeat is refused as before.
  A refusal at the address Pocket ID sends the browser back to (cancelled there, started more than 10 minutes
  ago, an answer that does not check, the limit, Pocket ID not reachable, an account that is not allowed) is
  a small page without script: what happened in one sentence and one link back to the panel. Which check of
  Pocket ID's answer failed is in the server log and the audit log only.
* Sessions: HMAC-signed `__Host-fairy_session` cookie (HttpOnly, Secure, SameSite=Lax, host-only; the plain name
  `fairy_session` only with `FAIRY_INSECURE_COOKIES`) that is valid only while its id is
  in `sessions.json`, within the idle timeout and absolute lifetime; revocable with `fairy admin sessions`.
  The idle timeout counts real use only: writes the panel accepts (a request it refuses, for example a form
  post from another site, never counts), and requests the page marks `X-Fairy-Active: 1` because there
  was pointer / key / touch input in the last minute (`POST /api/me/active` is its explicit signal). The live
  stream and the page's timers never count, so a tab nobody touches signs out, and its stream ends.
* The Sessions page (`/api/me/sessions`, `/api/admin/sessions`): a person sees and ends their own sessions, an
  admin everyone's. The browser never gets a session id: a session is named by a keyed hash of its id (not a
  cookie, not guessable, looked up only among the sessions the caller may end). Ending a session other than
  one's own current one always needs its own "Confirm it's you": a confirmation made for another action does
  not count, also not inside `step_up_window_s`. Reading the list needs the session only, like every other
  read, so whoever holds a copy of a cookie can see that person's sessions; they cannot end them. What the
  page shows of a browser is the client's own text (User-Agent, cut to 256 bytes, control characters removed)
  and is escaped; the address is taken as everywhere else (`trusted_proxies`). The audit log has every
  sign-out with who, whose session and from which address, and never a session id or cookie. That holds for
  `fairy admin sessions revoke <id from the list>` too: its entry names the account and the address of the
  session it ended, not the characters that were typed.
* Uninstall agent (`POST /api/systems/{id}/uninstall`, `internal/web/api_uninstall.go`): never without a
  passkey approval that the machine checks itself, for "uninstall" on that machine alone, used once. The panel
  always asks the machine for its challenge, and never believes an answer that none is needed; a machine
  without the check refuses it (`approval_off`), and so does one whose own `config.yaml` has not switched it
  on. The control token alone, wherever it leaks, uninstalls nothing. What the machine removes is fixed there:
  nothing in the request chooses it.
* Switching a plug's socket (`POST /api/power/socket`, `internal/web/api_plug.go` and `plug.go`): the panel
  holds no Home Assistant token and never talks to Home Assistant. It asks the agent that reads the plug for
  one socket and one direction ("on" or "off"), with the tag of the socket's row and a passkey approval that
  the agent checks itself; the approval is made for exactly that request and the agent uses it up. Whether a
  socket can be switched at all is set in the agent's own config.yaml at the machine, and the panel has no
  request that changes it. Admins only, browser session only (no API token), CSRF header, kill switch, the
  rate limit of control actions, and an audit entry for every attempt. The panel's locks and its question
  about a running machine are guards against a mistake, from links in config.yaml; a panel that was taken
  over has none of them, and what holds then is on the machine
  ([Switching a plug's sockets](#switching-a-plugs-sockets)). A socket's name and an agent's sentence are
  shown as text.
* "Update unpowered hosts" (`/api/admin/wake-update`, `internal/wakerun`): a run sends only what an
  admin can already send by hand, through the same code and the same checks (wake through a relay, the
  agent's own update, the delayed shutdown, its cancel); there is no new agent request and nothing is run on
  a machine. Starting a run always needs its own "Confirm it's you", also inside `step_up_window_s`, and the
  confirmation is for exactly the machines and options in the request: the dialog and the audit log show the
  list and a short number made from it, and what runs after the sign-in is that same request. Admins only,
  browser session only (no API token), CSRF header, kill switch. A machine takes part only after an admin
  switched it on for this (a control action of its own). One place in the code decides whether a machine
  may be switched off (`mayShutDown` in `internal/wakerun/shutdown.go`), from what the run itself saw; a
  machine that was on is never switched off. The run's requests go through the per-host power switch, the
  kill switch and the audit log like every control action (the cancel of a countdown passes both switches,
  for a run as for a click), and are paced below the agents' own limit. Text
  from an agent (an update's error) is shown as text. The journal has no secrets and is never read as an
  instruction: after a restart the panel reports and does nothing.
* API tokens: `fy_…`, CLI-created only, stored as SHA-256, scope `read` or `control`, optional expiry, never
  accepted on `/auth/*`, the settings endpoints or the Users page, nor (they cannot "confirm it's you") for
  stopping / starting the elevated helper, Add host, Re-pair, Remove, cancelling a waiting Add host, and for
  "Update unpowered hosts" (starting a run, cancelling it, switching a machine on or off for it), which need a browser sign-in. Otherwise `control` acts as an admin; `read` sees every
  site, or only `--sites A,B`. A token owned by a panel user is capped to that user's current role and sites; a token whose owner is not
  (or no longer) in `users.json` has no access. Only `--owner system` tokens keep their own scope.
* Writes: admin role (or control-scope token), CSRF header `X-Requested-With: fairy` + Origin /
  Sec-Fetch-Site checks for browsers, kill switch, per-host power flags, rate limits, typed confirmation for
  destructive power actions, append-only JSON-lines audit log (+ Audit page), optional ntfy/Discord notification
  (it names people by their user names, never by an address).
  One write passes the kill switch and the per-host power flag: the cancel of a pending shutdown, reboot or
  sleep countdown (it only stops an action; everything else in this list applies to it). Past the kill switch
  it goes for a signed-in admin only: an API token's cancel is refused while the kill switch is on (423), like
  every other write of a token.
  The audit log is bounded: lines are capped at 8 KiB, the file rotates by size (`audit_max_mb`, `audit_keep`;
  the Audit page shows the current file), and entries anyone can cause without signing in (rejected API tokens,
  failed or rate-limited sign-ins) are limited to 10 per client IP per minute and 300 in all, the rest summed
  up in one `audit.suppressed` entry a minute. An audit write failure never blocks a sign-in but is logged loudly.
  Changes to users and sites: admin browser session only, CSRF checks, step-up (same window), audited + notified;
  the kill switch does not block them.
* `trusted_proxies` is used to find the client IP: for rate limits, the audit log, and as the address a
  "Confirm it's you" is bound to (a wrong list makes every client look like the proxy). By default the list
  is the panel's own host (127.0.0.1 and ::1), for a reverse proxy that runs there: so every program on that
  host can connect to the panel and name any client address in `X-Forwarded-For`. A local account there that
  also holds a copy of an admin's session cookie can pass for the address that confirmed; keep other accounts
  off the panel's host, or the panel in a container of its own. The login limiter
  (`login_rate_per_min`) counts per client IP, and per user for a signed-in step-up, so attempts from other
  addresses do not use up an admin's budget for confirming a control action. A copy of the admin's own cookie,
  or another site that makes the admin's browser open `/auth/login` about 20 times a minute, still does, and
  each such request makes a waiting "Confirm it's you" forget its action: "Continue" then answers "too many
  sign-in attempts" (with the seconds to wait) or "no longer waiting" until the minute is over. Nothing runs because of it.
* Strict CSP, HSTS (https), frame/referrer/permissions policies, generic 500s, no secrets in logs or errors.
* The sign-in wallpaper is, like the logo, handed out without a sign-in. Its route (`/branding/wallpaper`)
  reads no file name or other parameter from the request: it sends the one stored picture or 404, as
  `image/png`, `image/jpeg` or `image/webp` (what the content was found to be at the upload, checked again at
  every start), with `nosniff` and its own `Content-Security-Policy: default-src 'none'`, at most 4 downloads
  at a time per address. The page's Content-Security-Policy did not change for it.
* Sign-out is a POST with the CSRF header (no cross-site sign-out); visiting `/auth/login` keeps a valid session
  until a new sign-in completes (a sign-in that fails because `users.json` cannot be written ends it too).
* A sign-out that cannot be written to `sessions.json` (disk full, read-only folder, wrong owner) answers 503
  and says so. The session is then ended in the panel's memory only: a copy of its cookie is refused until
  the panel restarts, and **after a restart that session is valid again** until it idles out or reaches
  `session_max_age`. So when you see that message or its line in the log: make the file writable again, then
  end the session for good on the panel host with `fairy admin sessions revoke-all` (everyone signs in once
  more), or with `fairy admin sessions list` and `fairy admin sessions revoke <id from the list>` for that one
  session. The browser that signed out no longer has the cookie, so signing out there once more is not
  possible.
* `last-seen.json` in the data folder is the one file that decides nothing: the time each agent last
  answered, written about once a minute while machines answer and when one stops answering, and read at
  start so that a machine that is off is shown with "last seen 3 h ago" instead of "never". Nothing but
  that line reads it ("Update unpowered hosts" still takes a machine for off only after 15 minutes without
  an answer since the panel started). A damaged or empty `last-seen.json` is not used: the panel
  starts all the same, moves the file to `last-seen.json.bad` (one older copy is replaced), starts a new
  one and says so once in its log. A symbolic link or a folder at that name is never touched: nothing is
  read or kept until it is taken away.
* `power-day.json` in the data folder is the other file that decides nothing: the last 24 hours of every
  power source, a point a minute ([Last 24 hours](#last-24-hours)). The sources' ids with their watts, volts,
  amperes and kWh counters; no name, no address, no token. It is written by the panel alone (mode 0600, in one step, every five
  minutes and at a stop, never while a poll waits for it), read once at start, and never through a symbolic
  link. A file that cannot be used is not used and is replaced by the next write; a link or a folder at its
  name is left alone, and then nothing is kept. Its content reaches a browser only through
  `GET /api/power/day`, which answers for a source the caller sees on the Power page and gives the same 404
  for one that is hidden as for one that does not exist.
* State files fail closed: an unreadable `users.json`, `sessions.json`, `tokens.json` or `state.json`, and a
  corrupt `users.json` or `state.json`, stops the panel at start, and at run time such a file grants nothing
  (no sessions, control off) instead of being read as empty; it is never overwritten. A file that exists and
  is empty (0 bytes) counts as corrupt: the panel never writes one, and read as "nothing yet" it would switch
  the kill switch off and make the next sign-in the first admin again. Only a file that does not exist is a
  fresh start. The message names the file; restore it from a backup, or move it aside (for `users.json` that
  means: the first sign-in through `oidc.control_groups` / `oidc.bootstrap_admins` becomes admin again, and
  the list of removed people is gone; the message says so). A corrupt or empty `sessions.json` or
  `tokens.json` does not keep the panel down: at start it is moved aside as `sessions.json.corrupt-<UTC time>` /
  `tokens.json.corrupt-<UTC time>` (for example `sessions.json.corrupt-20261112T140501Z`; never over an older copy, and the five
  newest copies of a file are kept), one ERROR in the log names it, and the panel starts with nobody signed in (everyone
  signs in again) or with no API token valid (make new ones). If the damaged file cannot be moved, the panel
  starts all the same and the ERROR says that the file is still in place: move it away yourself. A damaged
  `settings.json` (everybody's page settings) is kept aside the same way, with one ERROR, and the settings
  start over with the defaults. A `settings.json` that cannot be read at all at some moment (an I/O error, too
  many open files) is left in place, with one ERROR: the settings show as the defaults and a save is refused
  until the file can be read again. In `state.json` a kill switch that is there in another shape than Fairy writes
  it (a hand edit such as `"control_disabled": true`) counts as ON, and so does a per-host power list that is
  not a list of host ids (power control is then off for every host, and `fairy admin host <id> power-control`
  changes nothing and says how to put the list right); one ERROR names the key. That command takes a system's
  id as the panel has it (a Proxmox node's is `node-<name>`, not the id of its agent) and refuses any other. Every file the panel replaces is first written to the disk in full and then renamed into place, so
  a power cut leaves the old or the new content. Files are written `0600` by the service user, and
  `fairy admin` commands that change something refuse to run as another user (use
  `sudo -u fairy fairy admin ...`).
* Defence in depth: process command lines are redacted by the panel too; fan duty is never set below 30 %;
  background uploads need a role and are rate limited; revoking a token ends its live streams.
* The API docs page (`/docs`, `enable_docs`, default `false`) needs a sign-in and a role. Keep it off unless
  you use it.
* Live updates: at most 8 open Fairy tabs (live-update connections) per user or API token, 200 for the whole
  panel. One more answers "too many live-update connections": close another tab.
* An agent's answer may be 1 MiB with 64 KiB of headers; a longer one is not read to its end and the host
  shows offline with "invalid response". At most two answers are unpacked at the same time.
* What one Proxmox API may put into the panel is limited like an agent's answer, because a node added with Add
  host supplies its own API address, token and CA: 4 MiB for the list of the cluster (256 KiB for every other
  answer, 64 KiB of headers), at most **64 nodes** and **2000 VMs and containers** per `proxmox:` entry or added
  node (Proxmox supports clusters of up to 32 nodes; a template that is not shown does not count), names and
  tags cut like an agent's, two CPU-model requests at a time per cluster. A cluster that lists more is shown up
  to the limit (the first rows) and the panel's log says so once: "the Proxmox API lists more than the panel
  takes from one source". Nothing is kept for a guest or node that is no longer listed.
* Texts from machines: every text an agent or a Proxmox API sends (host name, OS, sensor and disk names, a
  version, an error message, a guest's name and tags) is cleaned where the answer comes in, before the panel
  keeps, shows, logs or sends it on: escape sequences (colours, cursor moves, window titles), control
  characters and direction overrides (the character that makes `gpj.exe` read `exe.jpg`) are removed, a line
  break becomes a space, and every text has a longest length. From the answer of a newly paired machine the
  panel keeps `agent_version` only when it is a version and `hostname` only when it is a computer name
  (letters, digits, `.`, `-`, `_`, at most 64). `fairy admin` applies the same rule to everything it prints.
  The page escapes HTML wherever it inserts a text; that has not changed.
* Memory: `deploy/fairy.service` sets `MemoryMax=512M`. `fairy update` never replaces the unit file, so an
  older install gets this line by hand, once (see [Upgrading to this release](#upgrading-to-this-release)).
* See `SECURITY-FIXES.md` for the 2026-11 review fixes and what to configure.

Three rules for the people who use the panel:

1. **"Confirm it's you" that you did not ask for: do not approve it.** A passkey prompt belongs to the action
   you just started. If one appears on its own, close it. Closing the dialog (Cancel, Escape or clicking
   outside) also throws the waiting action away.
2. **Take people out on the Users page**, not only in Pocket ID. Leaving the allowed group in Pocket ID does
   not end a panel session that is already open. **Remove** on the Users page signs the person out everywhere
   and revokes their API tokens.
3. **A tab nobody touches signs out** after `session_idle_timeout` (4 hours unless you set it), and every
   sign-in ends after `session_max_age` (1 day unless you set it). That is meant. Sign in again.

Session and "Confirm it's you" settings in config.yaml (all optional):

| Key | Default | What it takes |
| --- | --- | --- |
| `session_max_age` | `86400` (1 day) | whole seconds (`86400`) or a text such as `36h`, `1d`; at least 5 minutes |
| `session_idle_timeout` | `14400` (4 hours; or `session_max_age`, when that is shorter) | whole seconds or a text such as `30m`, `4h`, `1d`; at least 1 minute, at most `session_max_age` |
| `step_up_window_s` | `180` | seconds, 30 to 86400: how long one "Confirm it's you" covers further control actions |
| `step_up_per_action` | `false` | `true`: every control action needs its own "Confirm it's you"; the window is not used |
| `step_up_prompt_login` | `false` (`true` in the example file) | `true`: Pocket ID is also asked to show its sign-in every time |

## Map of the code

How a request flows: `cmd/fairy` starts the **poller** (which fills an in-memory cache from Proxmox, agents,
power sources and UPSes on a schedule) and the **web** server (which answers the API and the UI from that
cache). Each folder below is one Go package; inside a package, files are named after what they contain.

| Folder | What it does |
| --- | --- |
| `cmd/fairy` | The `fairy` program: `main.go` picks the sub-command, `serve.go` starts the panel (or demo mode), `update.go` is `fairy update`. |
| `internal/web` | HTTP server: security headers, Pocket ID login (`auth.go`, `oidc.go`, `policy.go`), signed session cookies (`session.go`), who may see and do what (`grant.go`), what each user sees (`view.go`: every response and the stream are filtered here), API endpoints (`api_*.go`, the Users page's in `api_users.go`, the Sessions page's in `api_sessions.go`, "Update unpowered hosts" in `api_wakeupdate.go`), the checks in front of every control action and admin change (`guards.go`), live updates (`stream.go`), API docs (`docs.go`), demo preview (`demo.go`) and the embedded UI (`static/`). |
| `internal/poller` | Polls everything in the background and builds what the API shows: Proxmox (`proxmox.go`), agents (`agents.go`), the merged system list (`snapshot.go`), cluster and all-hosts totals (`summary.go`), per-host polling rate (`pollctl.go`), `health.json` (`health.go`), and the real network calls (`httpbackend.go`). |
| `internal/scheduler` | Runs each source as a job at its own interval: overrides, pause, boost while viewing, never overlapping. |
| `internal/normalise` | Turns raw Proxmox and agent data into the one "system" shape the UI uses. |
| `internal/power` | Wall power on the panel: retry/backoff per source (`runner.go`), totals and history (`manager.go`), devices reported by agents (`remote.go`), the `type: agent` component-power metrics (`agentpower.go`), and the last 24 hours of every source, a bucket a minute (`day.go`), with their file `power-day.json` (`dayfile.go`). The device types themselves are Fairy-agent's `pkg/power`. |
| `internal/ups` | UPSes on the panel: state and history (`ups.go`), on-battery / restored events (`events.go`). The NUT sources are Fairy-agent's `pkg/ups`. |
| `internal/powerctl` | Which power actions a system offers (and why not) and carrying them out: agent, Proxmox API or Wake-on-LAN. |
| `internal/wakerun` | "Update unpowered hosts": the run as a state machine per machine (`wakerun.go`, `steps.go`), the one place that decides a shutdown (`shutdown.go`), pacing below the agents' limit (`pacer.go`) and the journal `wake-update.json` (`journal.go`). It knows no HTTP: the web package gives it the panel's wake, update and power calls. |
| `internal/config` | Reads and checks `config.yaml` (`config.go`, `validate.go`) and secrets from `fairy.env` / the environment (`env.go`). |
| `internal/admin` | The break-glass CLI `fairy admin`: one file per command (users and sites, tokens, sessions, control, audit, config check, health). |
| `internal/access` | `users.json`: users (by OIDC subject) with a role and sites, the list of sites, and which site each host / power source / UPS is assigned to. |
| `internal/adminstate` | `state.json` and `sessions.json`: kill switch, per-host power flags, polling overrides, the machines switched on for "Update unpowered hosts", the hosts' custom model names (`hostmodel.go`), the link overrides of "Edit host" (`hostoptions.go`) and what it changed about a machine itself, its name, its Wake-on-LAN details and its own run timings (`hostedit.go`), the run timings changed in the panel (`runtimings.go`), the session list. Also `machines.json` (`machines.go`) and `last-seen.json` (`lastseen.go`: when each agent last answered, so that a machine that is off when the panel starts is shown with that time and not with "last seen never"). |
| `internal/statefile` | Safe shared JSON files (state, sessions, tokens, users): lock, re-read, write to a temp file, rename (so CLI and server never lose changes). |
| `internal/tokens` | Personal API tokens (`fy_...`), stored only as hashes in `tokens.json`. |
| `internal/audit` | The append-only audit log and its reader (Audit page, `fairy admin audit tail`). |
| `internal/health` | `health.json`, the status file the panel writes for `fairy admin health`. |
| `internal/settings` | Per-user UI settings and uploaded background images; the sign-in wallpaper (`signin.go`). |
| `internal/updates` | The latest Fairy-agent / Fairy-dashboard release for the Updates page (GitHub, cached, never blocking). |
| `internal/notify` | Optional ntfy / Discord message on control actions and notifications. |
| `internal/notifications` | The Notifications page: events and per-user read / dismissed marks (`notifications.go`), made from the poller's snapshots on state changes only (`watcher.go`). |
| `internal/managed` | Hosts added with Add host: `managed-hosts.yaml` and `secrets/`, merged with config.yaml. |
| `internal/enrollment` | Add host: join codes, the command per OS, the pairing loop (waiting -> paired -> online), pairing v2 (panel side), Tailscale-only pairing. |
| `internal/panelupdate` | Update panel: starting `fairy-panel-update.service` and reading its status file. |
| `internal/security` | Finds the real client IP behind nginx (rate limits, the audit log, and the address a "Confirm it's you" belongs to). |
| `internal/model` | The JSON shapes of the API (field names match the Python prototype). |
| `internal/jsonx` | Helpers for reading loosely-typed JSON from Proxmox, agents and devices. |
| `internal/apierr` | The error type that becomes an HTTP status + `{"detail": ...}`. |
| `internal/demo` | `fairy serve --demo`: a simulated homelab (fake Proxmox, agents, plugs, UPS, BMC). |
| test build | Only with `go build -tags fairytest`, never in a release ([TESTING-LOCAL.md](TESTING-LOCAL.md)): `cmd/fairy/testmode.go` (what it refuses to start with, its own folder), `internal/web/testmode.go` (sign-in and "Confirm it's you" without Pocket ID, the banner), `release/key.go` (the release key, for Add host). `cmd/fairy/testmode_off.go` is what every other build has instead. |
| `internal/approval` | The check on the machine itself, the panel's part without HTTP: the list of requests an approval covers and its nonce (`approval.go`), the panel's own checks of the ID token, the proposal a Turn on sends (`trust.go`), which machine an approval is for (`binding.go`; the record is `internal/adminstate/machines.go`, kept up by `internal/poller/machines.go`). `internal/web/approval.go` is the round trip, `approval_control.go` asks the machines and attaches the approval, `api_approval.go` is Turn on. |
| `internal/agentcontract` | The panel <-> agent contract test: the panel's real poller, normaliser, power/UPS managers and web API against the real `fairy-agent` handler (fake collectors, fake BMC, fake devices). `approval_test.go`: the check on the machine itself, with the agent's real gate and a fake Pocket ID; `binding_test.go`: which machine an approval is for (a relayed challenge, one id on two hosts, a changed id, a restart). |
| `internal/testutil` | Shared test fixtures. |
| `deploy/` | Example `config.yaml`, `fairy.env`, the systemd unit `fairy.service`, nginx, the `fairy-update` wrapper, the Update panel unit and its polkit rule. (The agent's install files are in Fairy-agent.) |
| `.github/workflows` | `release.yml` (signed release on every push to main), `ci.yml` (tests on pull requests). |

Shared code imported from [Fairy-agent](https://github.com/n3ptune-cpu/Fairy-agent) (`github.com/n3ptune-cpu/Fairy-agent/...`):

| Package | What the panel uses it for |
| --- | --- |
| `pkg/devices` | Device protocols: Shelly/Tasmota/Redfish parsing, NUT client, HTTP helpers, digest auth, and `Describe`, which turns errors into short safe messages. |
| `pkg/power` | One power source per device type (`shelly`, `tasmota`, `nut`, `redfish`/`ipmi`, `agent`, and `homeassistant`, which only an agent reads), built from a `power_sources:` entry. `DropRemoved` takes out entries of a type that is no longer read (`tuya`). |
| `pkg/ups` | NUT UPS sources built from an `ups:` entry, and which systems each UPS powers. |
| `pkg/redact` | Removes passwords/tokens from process command lines (in the agent, and again in the panel). |
| `pkg/configutil` | The id rule (`ValidID`) and secrets referenced by environment variable name (`EnvSecret`). |
| `pkg/enroll` | Add host: join codes, the pairing v2 request sent to the agent's `/pair`, and its sealed answer. |
| `pkg/release` | Signed releases: signature checks, the GitHub download, the swap / restart / rollback installer and the `update` command shared with `fairy-agent update`. |
| `pkg/agent/api` | The contract types of the check on the machine itself: the canonical request text, the nonce, the hash of a proposed trust, codes and limits. |
| `pkg/approval` | The machine's own check. The panel uses it to validate what a Turn on proposes exactly as the machine will; the tests use its gate as the machine. |
| `pkg/agent`, `pkg/agent/...` | Only in `internal/agentcontract`'s test: the agent's HTTP handler, fake collector and fake BMC. |

## Notes

* Frontend changes vs. the prototype: CSRF header value `fairy`, localStorage keys `fairy-*`, CLI hint text.
* Tuya plugs (the local protocol) are no longer read. An old `type: tuya` entry in `power_sources:` is
  ignored: `fairy serve` says so once at start (a warning), `fairy admin config check` prints a `note` line
  for it, and the panel starts as before. Remove the entry when you see the line.

## Licence

MIT, see [LICENSE](LICENSE). Fairy-agent is MIT-licensed too.

The marks the panel shows for a host's system (Windows, Proxmox VE, the Linux distributions) are listed with
their sources and licences in [THIRD-PARTY-ICONS.md](THIRD-PARTY-ICONS.md). They are trademarks of their
owners and are used only to show which system a host runs.
