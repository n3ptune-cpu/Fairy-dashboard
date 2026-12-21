package web

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"regexp"
	"strings"
)

// A compact, hand-maintained OpenAPI description of the JSON API (paths, methods, summaries). /docs renders it
// with Swagger UI; both need a signed-in user with a role (the JSON also accepts an API token, /docs only a
// browser session).
var apiDoc = []struct{ method, path, summary string }{
	{"GET", "/api/admin/host-management", "Agent inventory with desktop notification availability (admin sessions only)"},
	{"POST", "/api/admin/hosts/{id}/lock", "Queue a desktop session lock. Requires an admin session, CSRF, local tray consent and a fresh passkey approval checked by the agent."},
	{"GET", "/api/systems/{id}/platform-profile", "Show the Linux power and firmware thermal profiles"},
	{"POST", "/api/systems/{id}/platform-profile", "Switch Linux platform profile using a fresh passkey approval"},
	{"GET", "/api/systems/{id}/fan-minimum", "Read the requested Windows Fan Control minimums by group"},
	{"POST", "/api/systems/{id}/fan-minimum", "Approve and request a five-minute fan minimum. Set percent to 0 to clear it."},
	{"POST", "/api/admin/hosts/{id}/notify", "Queue one plain-text desktop message on a locally opted-in agent. Admin session, CSRF and control token required. 202 means queued."},
	{"GET", "/api/me", "Current user, their role (admin | viewer | pending) and the sites they see. `shown_as`: how the panel names this person to everybody (the account's user name, the claim preferred_username; `(address hidden)` or `(name hidden)` while the account has none). `name` and `email` are the caller's own"},
	{"GET", "/api/audit", "Audit log, newest first (admins only). Query: q (a part of a user name, an account id, a token, a source, or of the address or name an entry was written with), action, host, before, limit. Every entry is as it was written (`actor`: the account's e-mail address, marked when it is not verified; `sub`; `username` when the account had a user name then) plus `who`: the user name the panel names the person by. `private`: the e-mail addresses and names of the known accounts, which the Audit page draws as dots until they are clicked; it is for an admin in a browser, and an API token gets an empty list. The Users page and this log are the only answers that carry another account's address or name"},
	{"GET", "/api/systems", "The systems you may see (normalised). Query: kind, status, group. `status` is online | offline | stopped | stale | paused | error; an `error` entry is a system whose data the panel cannot show: every key is present, lists are empty, measured values are null and `error` says why"},
	{"GET", "/api/systems/{id}", "One system"},
	{"GET", "/api/systems/{id}/processes", "Top processes (fetched on demand from the agent). Query: limit, sort=cpu|mem|gpu"},
	{"GET", "/api/summary", "Status counts, per-cluster totals and all-hosts totals (CPU, memory), over what the caller may see"},
	{"GET", "/api/power", "All power sources + total wall power. A socket an admin cannot switch has `why` and, for the panel's own reasons, `lock`: reads_plugs, home_assistant, home_assistant_unknown, home_assistant_unset, panel, link_unknown (all of them for on and off), and panel_unknown, which holds for off alone and is on a socket that is on: the panel cannot follow an id of `panel_hosts` to a machine right now, does not know which machine it runs on, and switches no socket off until the row is there or the configuration is corrected (`note` says which)"},
	{"GET", "/api/power/history", "Ring buffer (default 1 h) for sparklines. Query: source"},
	{"GET", "/api/power/day", "One power source's last 24 hours, a minute per element. Query: source (an id of /api/power; 404 for a source the caller does not see, the same as for one that does not exist). {source, step_s (60), now, start (Unix seconds of element 0), min, avg, max (watts of each minute), volts, amps (the minute's last; left out when the device reports none), summary}: parallel lists from the first minute with readings to the last, `null` for a minute without readings (never 0). `summary` (null: no readings): from, to, covered_s, min_w, avg_w, max_w, min_at, max_at, energy_kwh, energy_est_kwh, energy (counter | estimated | mixed: only increases of the device's kWh counter are counted, a counter that went down has restarted; a stretch without a counter value, or in which the counter stood still while the device measured power, counts with average watts x time, and energy_est_kwh is that part; mixed is 2 % to 98 % of the number estimated, counter less, estimated more; time without readings is in the number where the counter went on through it by an amount the device could have used, and where its increase was more than that the time is left out and the day is mixed, also with energy_est_kwh 0), volts_min, volts_max, amps_min, amps_max. All of it over the minutes with readings"},
	{"POST", "/api/power/socket", "Switch one socket of a plug on or off: {source: the id of a source of /api/power, socket: the id of one of its `sockets`, to: on | off, tag: the socket's `tag` as /api/power gave it, cut: bool, confirm}. Admins, browser session only (no API token), CSRF header, the kill switch, and the limit on control requests first (429 before anything is looked at). Every switch, on and off, needs its own passkey approval, which the machine that reads the plug checks itself: 401 step_up_required with `approval`, `action` and `signs` (what is switched, and what hangs on it); after the approval the kept request is sent, once. One request is one socket and one direction; there is no toggle. Whether a socket can be switched is set on that machine, never here: /api/power says it per socket (`switchable`, and `why` when not, with `lock` when the panel itself never switches it: it feeds the machine that reads the plugs, Home Assistant's machine or the panel's, or the node under one of them; its link names no row, or cannot be followed to a machine the panel has; or the agent's entry has no home_assistant_system, or one that names no row). Two questions come before a switch-off. 409 with code `machine_running` (and `machine`, `system_id`, `state`: running, asleep or unknown): the machine on the socket runs, or is not known to be off (that it does not answer is no sign of that; for a socket that is linked to a VM or a container, or to an agent that runs in one or beside a node's own agent, the machine is the Proxmox node under it, and `guest` names what the link names); send the request again with cut: true and confirm: that machine's name to cut its power all the same. 409 with code `nothing_linked`: the panel does not know what is plugged in; send it again with cut: true. 409 with code `situation_changed`: cut where the panel asks no question, or, after the approval, what the passkey was asked for is not what would be asked now; nothing was sent, look again. 200 {ok, source, socket, to, was, state, confirmed, message}: `confirmed` false means the request was sent and the socket did not show the new state within 10 s. 404 no such socket; 409 the socket changed (another tag), cannot be switched or has no state right now; 422 a body that is not one socket and one direction; 502 no answer of the machine: it may have been switched. Audited as plug.switch, every attempt with its own entry, refused ones too; a request over the limit is no attempt, but the replay of an approved switch that meets the limit is written as refused (rate_limit). A viewer of some sites, and a read token that is limited to some, gets no socket that feeds a row they may not see, whether or not they see the agent that relays the plug, and none whose link names no row (/api/power and the stream: `sockets_hidden` counts them)"},
	{"GET", "/api/ups", "All UPSes: state, battery, load, linked systems, history. `stale` with `error` can come with any `status` (a value the UPS reported was dropped, or the UPS left its server's answer)"},
	{"GET", "/api/ups/events", "UPS transitions (newest first). Query: limit, after"},
	{"GET", "/api/systems/{id}/fan", "Fan mode, RPMs, watchdog events, modes the BMC refused (unsupported_modes)"},
	{"POST", "/api/systems/{id}/fan/mode", "Set BMC fan mode (control group + `X-Requested-With: fairy` header)"},
	{"POST", "/api/systems/{id}/fan/duty", "Set zone duty % (requires mode=full; agent enforces minimum + temp watchdog)"},
	{"GET", "/api/settings", "Current user's UI settings (session only)"},
	{"PUT", "/api/settings", "Replace UI settings (CSRF header required)"},
	{"POST", "/api/settings/background", "Upload a background image (raw body; PNG/JPEG/WebP/GIF/AVIF, max 8 MiB, no SVG)"},
	{"GET", "/api/settings/background", "The uploaded background image"},
	{"DELETE", "/api/settings/background", "Remove the uploaded background"},
	{"GET", "/api/admin/signin-wallpaper", "The sign-in wallpaper's state: {set, type, bytes, version, max_bytes} (admins, browser session). The picture itself is public: GET /branding/wallpaper, 204 when none is set"},
	{"POST", "/api/admin/signin-wallpaper", "Set the picture behind the sign-in page (admins, browser session; CSRF header; raw body; asks to confirm it is you). PNG, JPEG or WebP by content, max 8 MiB; the file's name and Content-Type are not looked at. 415 for anything else, 413 too large"},
	{"DELETE", "/api/admin/signin-wallpaper", "Remove the sign-in wallpaper (admins, browser session; CSRF header; asks to confirm it is you)"},
	{"GET", "/api/systems/{id}/power", "Power actions for one system: available or why not, confirmation needed, pending shutdown. `kills_panel` with `warning` (admins): the panel itself runs on this row. That is every row `panel_hosts` names, the guest an agent that is named runs in, the node under it, and the row of every agent that runs in that guest or on that node beside the node's own agent (the rule of the socket lock `panel`); on such a row `confirm` of reboot, and of a guest's start, is `typed` like that of shutdown. Another guest of that node, and an agent in it, is not such a row. `panel_unknown` with `warning` (admins): the panel cannot follow an id of `panel_hosts` to a machine right now (no row has it, the node under it has none, the id is an agent's and a listed node's or guest's at once, or `links_to` leads back or over more than 8 agents: `warning` says which), so it does not know which machine it runs on, and this row is a host that may be it: `confirm` of reboot is `typed`, no host takes part in a run of Update unpowered hosts (the whole run is refused, also one that would only wake or update a machine), and no socket is switched off (the socket lock `panel_unknown`), until the row is there or the configuration is corrected"},
	{"POST", "/api/systems/{id}/power", "Shutdown / reboot / sleep / cancel / start / stop / wake (control group + CSRF header; `confirm` = the system name for typed actions). `cancel` stops a pending shutdown, restart or sleep and is never asked to confirm: no \"Confirm it's you\" and no approval of the machine (stopping is the safe direction, and a countdown can be ten seconds long). 409 when the countdown had already run out: nothing was cancelled. The kill switch (423) and the host's power switch (409) refuse every action but `cancel`: calling a pending shutdown, reboot or sleep off works while control is off (still admins, CSRF header, its own rate limit; the audit entry then carries `control_off`). With the kill switch on that cancel is accepted only from a browser session: an API token gets 423"},
	{"POST", "/api/systems/{id}/helper/stop", "Stop a Windows agent's elevated helper (admins, browser session only: API tokens get 403; CSRF header, recent sign-in; `confirm` = the host name). Fans go back to the BMC's automatic control, Core Temp / BMC readings pause"},
	{"POST", "/api/systems/{id}/helper/start", "Start a Windows agent's elevated helper again (same checks as stop)"},
	{"POST", "/api/systems/{id}/uninstall", "Uninstall the host's agent (admins, browser session only: API tokens get 403; CSRF header; `confirm` = the host name; a passkey approval the machine checks itself, never without one; Fairy-agent 0.11.0 with uninstall.enabled). The services go; config and tokens stay on the machine; the host stays in the panel"},
	{"GET", "/api/systems/{id}/poll", "Polling rate for one system: override, effective interval per source, floors, boost"},
	{"PUT", "/api/systems/{id}/poll", "Set the polling rate: seconds (1-300), \"paused\" or \"default\""},
	{"PUT", "/api/systems/{id}/custom-model", "Set a host's model name in the panel: {custom_model: \"<name>\"}; \"\" removes it. The system then carries `custom_model` (null: none) next to `hardware.display`, which stays what the machine reports. Admins, browser session only (API tokens get 403), CSRF header; no step-up, not stopped by the kill switch. 1 to 64 characters, one line; 422 for control, format (invisible, direction) and private-use characters, text that is not UTF-8, or a longer name; 404 unknown system; 409 a VM or container. Audited as host.model"},
	{"GET", "/api/stream", "Server-Sent Events: systems, systems_delta, summary, ups, power, ups_event, notes {unread, active_alerts}, notes_new {last, events, more, more_urgent}: the warnings and critical events made while the stream is open (what the page shows as pop-ups; `urgent` marks critical events and the ones that start an alert). Query: watch=<id>, notes_after=<id> (go on after that notification instead of now; nothing older than a minute). At most 8 open streams per user or API token (200 for the panel): one more gets 429 with Retry-After. An open stream never counts as use of the session and ends when the session ends"},
	{"GET", "/api/admin/users", "Users, sites and site assignments (admins, browser session only). Every user carries `username` (the account's user name at its last sign-in; absent: none yet), `shown_as` (how the panel names the person everywhere else), `email`, `name` and `email_verified`: true, false, or null (not known yet); only true means Pocket ID vouched for the address. The page draws `email` and `name` as dots until they are clicked. `named`: `shown_as` is a user name. Two accounts can have the same user name (the same but for the case of its letters, characters that draw nothing, and the number and kind of its spaces): one is shown by the plain name (an admin before a viewer before one that waits, then the one that has had it longest, `username_since`, then the smaller account id), every other one by the name with the start of its account id (`Juniper · id 3f6c1d`); `same_username` has the ids of the other accounts for each of them. `username_note` says why a user name is not simply what the account is shown by: `same_username`, `panel_mark` (it is written like a text of the panel's own, with a `·`, a bracket, or as a word such as `root`: always shown with the start of the account's id), `is_address` (it is an e-mail address: not shown), `is_account_id` (it is another account's id: not shown)"},
	{"PUT", "/api/admin/users/{sub}", "Set a user's role and sites: {role, sites} (admins; step-up + CSRF header)"},
	{"DELETE", "/api/admin/users/{sub}", "Forget a user (admins; step-up + CSRF header; never the last admin)"},
	{"POST", "/api/admin/sites", "Create a site: {name} (admins; step-up + CSRF header)"},
	{"PUT", "/api/admin/sites/{name}", "Rename a site: {name} (admins; step-up + CSRF header)"},
	{"DELETE", "/api/admin/sites/{name}", "Delete a site (admins; step-up + CSRF header)"},
	{"PUT", "/api/admin/assign", "Put a host, power source (power:<id>) or UPS (ups:<id>) into a site: {target, site}; site null = default"},
	{"GET", "/api/admin/updates", "Agent versions, self-update state and the latest Fairy-agent release (admins only)"},
	{"POST", "/api/admin/updates/{id}", "Make one agent install the latest signed release (admins; step-up + CSRF header; self_update agents only)"},
	{"POST", "/api/admin/updates", "Update every agent that can update itself (admins; step-up + CSRF header)"},
	{"POST", "/api/admin/update-check", "Check GitHub for new agent and panel releases now, answer with the Updates page (admins, browser session; CSRF header; once per 30 s per panel)"},
	{"GET", "/api/admin/approval", "The check of approvals on the machines themselves (admins): {configured, issuer, client_id (the approval client's ID; the panel does not know a client's name), callback, keys (what Pocket ID publishes now: kid, alg, thumbprint), keys_error, machines, ready, required, broken, max, last}. Per machine (agent): `id`, `system_id`, `name`, `online`, `state` (off | required | broken | unknown; \"\": its agent does not know the check), `enforced_by`, `ready` / `why`, `users` (who would be allowed to approve: sub, name, why), `stale_keys`, `other_trust`, `set_by`, `set_at`, `last_known` (silent since the panel started: the state is from the panel's record), and the panel's decision about which machine it is: `binding` (no_record: it has the check on and no machine id is on record for it; changed | duplicate | vanished | too_old | unreadable; absent: in order) with `binding_text`, `with` (the hosts that have the same machine id), `can_accept` / `accept` (first | id | keep | off) and `held_by` (the hosts that keep the id it shows: it cannot be accepted here). For an admin in a browser only (an API token gets none of them): `machine_id` (the id on record), `shown_id`, `pinned` (turn-on | accepted: an id comes on record through Turn on or an admin's accept only, never because a host shows it), `pinned_at`, `pinned_by`. `last` is the report of the last Turn on: {at, by, results: [{id, name, outcome, text}]}"},
	{"POST", "/api/admin/approval/turn-on", "Switch the machine's own check of approvals on: {hosts: [agent ids]} (1-64). Admins, browser session only (no API token), CSRF header, the kill switch. The panel asks each machine for a challenge for the hash of what it would trust (Pocket ID, the Client ID of approval.client_id, the pinned key(s), the users) and answers 401 step_up_required with `approval`, `action` and `items` (one line per machine with who may approve); after ONE passkey approval the kept request sends each machine its proposal with the approval. 200 {results: [{id, name, outcome: accepted | proof_refused | already_set | offline | refused | not_asked, text}], message}; 409 when no machine could be switched on. Afterwards a machine is changed only on the machine (`fairy-agent helper-trust`): the panel has no route for it"},
	{"POST", "/api/admin/approval/accept/{id}", "Accept what the machine of agent {id} shows about its own check. The body says what the page showed, exactly one of {machine_id: the id the machine shows, in full} and {off: true}: its machine id (the host has the check on and nothing is on record for it; or it showed another id than the one on record, or the same id as another host: this host keeps it, the other stays flagged until it shows one of its own), or that it has no check any more. Admins, browser session only (no API token), CSRF header, the kill switch, and always its own \"Confirm it's you\" (401 step_up_required with `action`: what would be accepted, an id as its first eight and last six characters; and for an id `items`: one line, what to compare it with on the machine first). Nothing is sent to the machine. 200 {ok, accepted: id | off, message}; 409: the machine shows nothing to accept (it must be answering), it shows something else than the body says (it changed while the admin was confirming), or another host keeps the id it shows (one id is accepted for one host only: the machine needs an id of its own first)"},
	{"GET", "/api/admin/wake-update", "\"Update unpowered hosts\" (admins): {hosts, settings, latest, active, last, now, problem, max_hosts, off_after_s (after how long without an answer a machine counts as off: the value in force, 900 unless set)}. `settings` and `off_after_s` are the timings in force: config.yaml's wake_update: with what was changed in the panel laid over it (GET /api/admin/run-timings says where each comes from). Per host: `off_after_s` / `shutdown_delay_s` (only for a machine that has its own, from its systems: entry or changed in Edit host, and only when it is not the panel's value), `opted_in`, `can_join` / `why_not`, `can_wake` / `no_wake`, `relay`, `power` (off: no answer for the machine's `off_after_s`; on; unclear: anything between, with `not_sure`), `choice` (wake | update_only | \"\" with `why`), `version`, `behind`. `active` is the run that is going (null: none), `last` the finished ones; a run has `state`, `by`, `list_hash`, `hosts` (each with `state`, `text`, `mode`, `update`, `on`, times, a `log`, and its own `off_after_s` / `shutdown_delay_s` where the run used other values for it than its `settings`), `cancel`, `summary`"},
	{"POST", "/api/admin/wake-update", "Start a run: {hosts: [ids that are off: wake, update, switch off again], update_only: [ids that are on: update, never switched off], update_if_on: bool, timings: the page's `timings_stamp` and those of the listed machines' rows joined with \".\" (what the start dialog showed; 409 when the timings in force are other ones)}. Admins, browser session only (no API token), CSRF header, the kill switch, and always its own \"Confirm it's you\" for exactly this list (401 step_up_required with `action` and `items`; the kept request runs after the sign-in). 202 {id, list}. 400: a machine that is unknown, named twice, not switched on for it, or that cannot be woken; 409: a run is already going"},
	{"DELETE", "/api/admin/wake-update/{id}", "Cancel the run that is going: {switch_off: bool} (optional; false: the machines the run has woken stay on and are reported; true: they are still switched off again). Admins, browser session only, CSRF header, step-up; works with the kill switch on. 404: that run is not going"},
	{"PUT", "/api/systems/{id}/wake-update", "Switch a machine on or off for \"Update unpowered hosts\": {enabled: bool}. Off by default. Admins, browser session only, CSRF header, step-up. 409: the machine cannot take part (its agent has no self_update, or the panel runs on it)"},
	{"GET", "/api/admin/wake-update/waiting", "What the strip on every page shows (admins): {run (the run that asks for its second passkey now), by, confirm_by, left_s, hosts: [names], armed: [{run, id, name, at, latest, by_machine, sure, active}] (machines that may switch themselves off by a run's ticket, also after the run is over or the panel was restarted), now}. The stream's run_wait event carries the same without left_s and now."},
	{"POST", "/api/admin/wake-update/{id}/confirm", "The second confirmation of a run with machines that check passkey approvals themselves: asks each waiting machine for a challenge for exactly its update and its shutdown, then 401 step_up_required with \"approval\" and one line per machine; after the passkey the panel sends each machine its confirmation, once. Answers {message, lines, all_ok}. Admins, browser session only, CSRF header. 409: the run does not ask (any more), was confirmed already, or no machine takes a confirmation now (with the reasons)."},
	{"POST", "/api/systems/{id}/wake-update/keep-on", "Keep on: call off the self-switch-off of a machine that a run's ticket armed (the agent's cancel), then read what the machine says about its run. {stays_on, message}; 424 with the sentence when the cancel was not answered with ok, or the machine still shows its run (\"NOT cancelled ... it may switch itself off at HH:MM\"). Admins, browser session only, CSRF header, step-up; it passes the kill switch like every cancel."},
	{"GET", "/api/me/sessions", "Your own sessions (browser session; not while waiting for access): {sessions, idle_timeout_s, max_age_s}. Per session: `id` (a handle that names it here; never the session id), `current`, `signed_in`, `last_active` (null = not known), `ip` (latest request), `signed_in_ip`, `also_from` (other addresses it was used from since the panel started), `browser`, `user_agent`, `location` (empty in this version)"},
	{"POST", "/api/me/sessions/revoke", "Sign out one of your other sessions: {session: id}. CSRF header, and always its own \"Confirm it's you\" (401 step_up_required, the request is kept and runs after the sign-in). 404: no such session of yours; 409: it is the session you are using (use Sign out)"},
	{"POST", "/api/me/sessions/revoke-others", "Sign out every session of yours except this one (CSRF header; its own \"Confirm it's you\"). Answers {count}; with no other session nothing is asked and count is 0"},
	{"GET", "/api/admin/sessions", "Everyone's sessions, each with `user` {sub, username, you}: the account id and the user name the panel names the person by (admins, browser session)"},
	{"POST", "/api/admin/sessions/revoke", "Sign out any session but the one you are using: {session: id} (admins, browser session; CSRF header; its own \"Confirm it's you\")"},
	{"DELETE", "/api/me/pending", "Forget the action that waits for a step-up sign-in (CSRF header)"},
	{"POST", "/api/me/step-up", "Confirm the kept action: {pending_id, next}. Answers {url, action}: the sign-in address to go to, and what the panel will run after it. Browser session only, CSRF header, and only from the browser and address the action was kept for; 409 when nothing is waiting under that id"},
	{"POST", "/api/me/active", "Tell the panel that someone is using this page: keeps the session from idling out (CSRF header; answers 204). The UI sends it at most once a minute while there is input"},
	{"GET", "/api/admin/panel-update", "The panel's own update: ready or why not, running version, newer release known, last run's progress (admins)"},
	{"POST", "/api/admin/panel-update", "Start the panel's update unit (admins, browser session; sign-in from the last 2 minutes + CSRF header; never older)"},
	{"GET", "/api/notifications", "Events newest first, as this user sees them. Query: severity, type, host, unread=1, before, limit. severity=critical: the events with `alarm` (they start an alert: a host offline, a temperature over its limit, a UPS on battery or out of reach) and those whose severity is critical; severity=warning: the other warnings. A repeated event is merged into one that carries `count` (2 and up). `host` is the name of the event's machine; in the event of a switched socket (kind plug_switched, whose `system_id` is the machine on the socket) it is the machine that reads the plug for an admin and for whoever sees every site, and the machine on the socket for a viewer of some sites and a read token that is limited to some. `text` names a person by the user name. In an event of a version before build 17 the e-mail address it was stored with is replaced by the user name of the account that has it; in an event of this version an address (in a part a machine supplied: an error text, a socket's name) is replaced by `(address hidden)` and never looked up"},
	{"GET", "/api/notifications/count", "Unread events and active alerts for this user"},
	{"POST", "/api/notifications/read", "Mark events read: {ids} or {all: true} (CSRF header)"},
	{"POST", "/api/notifications/dismiss", "Hide events from this user's list: {ids} (CSRF header)"},
	{"GET", "/api/system-sites", "The site of every visible host and guest"},
	{"GET", "/api/admin/hosts", "Add host: panel address, Proxmox nodes (name: the node's own name, which is what POST takes as node; shown: the name its row shows when Edit host gave it another one), WoL relays, sites, hosts added with Add host (pairing: v2 = the agent's pairing answer was verified; absent = paired by an older panel; wake_relay_of: the machines whose Wake-on-LAN details, as changed in Edit host, name it as the sender, and lose that change when it is removed), enrollments (admins)"},
	{"POST", "/api/admin/hosts", "Add host: make a one-time join code and the command to run on the machine (admins, browser session only: API tokens get 403; step-up + CSRF header). 400: an address outside Tailscale (unless enroll.allow_non_tailscale); a name that cannot be told from the name of another host (the names shown, config.yaml's, the names given in Edit host: the message says whose). 409: the Fairy-agent release is too old (its install script lacks pairing v2, or takes the join code only on its command line); the panel never pairs the old way. The command hands the code to the installer on standard input (Linux) or in an environment variable (Windows)"},
	{"POST", "/api/admin/hosts/{id}/repair", "Re-pair a host added with Add host: a new join code (admins, browser session only: API tokens get 403; step-up + CSRF header). Body: confirm (the host's name), node_renamed (accept another Proxmox node name than the one it was added as). The answer is checked like a new host's"},
	{"DELETE", "/api/admin/hosts/{id}", "Remove a host added with Add host from the panel (admins, browser session only: API tokens get 403; step-up + CSRF header). What Edit host changed for it goes with it, and so does the whole Wake-on-LAN change of every other machine that names it as the sender of its wake packets (the message says which)"},
	{"GET", "/api/admin/enrollments/{id}", "An Add host's progress: waiting, paired, online, failed, expired, cancelled. pairing: v2 once the agent proved it has the join code; agent_hostname: what that machine calls itself. hint while waiting: agent_too_old (update the agent first; the same code pairs afterwards), legacy_join_code, unverified_answer (what answers at the address is not a Fairy agent that has the join code: not added, nothing it sent was used; the message says what to do, and the hint stays when the code expires), not_tailscale, rate_limited (the agent's limit of pairing requests a minute was reached; the panel asks less often for a while). warning: the machine runs a newer agent than the command installs. Query: reveal=1 (the code once, after a step-up: browser session only, only for the browser and address that confirmed this Add host, and only while that confirmation still counts; 403 otherwise, and the code stays where it is)"},
	{"DELETE", "/api/admin/enrollments/{id}", "Cancel a waiting Add host or Re-pair (admins, browser session: no API tokens; step-up + CSRF header; works with the kill switch on)"},
}

// apiDescription is the text above the route list: what holds for every route.
const apiDescription = "Homelab resource panel API. All `/api/*` routes need a session cookie (log in at `/auth/login`) or `Authorization: Bearer fy_...`; unauthenticated calls get `401` JSON.\n\n" +
	"**401.** `{\"detail\": ...}`. A session that ended (signed out, revoked, older than `session_max_age`, or not really used for `session_idle_timeout`) gets a plain 401 and its cookie is cleared: sign in again. " +
	"A control action or admin change that needs a fresh sign-in gets `detail.code` = `step_up_required` with `message`, `window_s` (how long one confirmation lasts), `auth_age_s` (age of the last sign-in as this check sees it), " +
	"`pending` (the request was kept) and, when it was kept, `pending_id` and `action` (the panel's own description of what would run): `POST /api/me/step-up` with `{\"pending_id\": ...}` answers with the sign-in address, and the panel runs the kept request once after that sign-in. " +
	"A request is kept only for the browser and address the session was signed in or last confirmed from; otherwise `not_kept` says why (`new_client`: sign in again with `/auth/login?step_up=1`, then repeat the request; `too_large`). A link never runs a kept request. " +
	"`per_action: true` is present when `step_up_per_action` is on: every such request needs its own sign-in. API tokens never get a step-up.\n\n" +
	"**Headers.** Writes need `X-Requested-With: fairy`. `X-Fairy-Active: 1` marks a request as made while someone is using the page: only such requests, writes and `POST /api/me/active` move the idle timeout, and only when they are answered without an error. " +
	"`X-Fairy-Action` (optional) is the action's label for the step-up dialog, percent-encoded UTF-8.\n\n" +
	"**429** carries `Retry-After`."

var paramRe = regexp.MustCompile(`\{(\w+)\}`)

func openAPI(version string) map[string]any {
	paths := map[string]any{}
	for _, d := range apiDoc {
		item, _ := paths[d.path].(map[string]any)
		if item == nil {
			item = map[string]any{}
			paths[d.path] = item
		}
		op := map[string]any{"summary": d.summary, "responses": map[string]any{
			"200": map[string]any{"description": "OK"}, "401": map[string]any{"description": "not authenticated"}}}
		var params []any
		for _, m := range paramRe.FindAllStringSubmatch(d.path, -1) {
			params = append(params, map[string]any{"name": m[1], "in": "path", "required": true, "schema": map[string]any{"type": "string"}})
		}
		if params != nil {
			op["parameters"] = params
		}
		item[strings.ToLower(d.method)] = op
	}
	return map[string]any{"openapi": "3.1.0", "info": map[string]any{"title": "Fairy", "version": version,
		"description": apiDescription},
		"paths": paths}
}

// Swagger UI is the one thing a Fairy page loads from another host, and only on /docs (enable_docs, off by
// default). Its two files are pinned to one release and to the SHA-384 of their exact bytes: the browser checks
// the hash before it runs or applies a file (Subresource Integrity) and refuses anything else, so a changed
// file on the CDN cannot run in the panel with the signed-in user's session.
//
// The hashes are of the files jsDelivr serves for swagger-ui-dist 5.17.14 (downloaded 2026-11-10):
//
//	swagger-ui.css        152071 bytes  sha256 40170f0ee859d17f92131ba707329a88a070e4f66874d11365e9a77d232f6117
//	swagger-ui-bundle.js 1452753 bytes  sha256 c2e4a9ef08144839ff47c14202063ecfe4e59e70a4e7154a26bd50d880c88ba1
//
// To move to another release change swaggerVersion and both hashes together:
//
//	curl -sL https://cdn.jsdelivr.net/npm/swagger-ui-dist@VERSION/FILE | openssl dgst -sha384 -binary | openssl base64 -A
const (
	swaggerVersion = "5.17.14"
	swaggerBase    = "https://cdn.jsdelivr.net/npm/swagger-ui-dist@" + swaggerVersion + "/"
	swaggerCSS     = swaggerBase + "swagger-ui.css"
	swaggerCSSHash = "sha384-wxLW6kwyHktdDGr6Pv1zgm/VGJh99lfUbzSn6HNHBENZlCN7W602k9VkGdxuFvPn"
	swaggerJS      = swaggerBase + "swagger-ui-bundle.js"
	swaggerJSHash  = "sha384-wmyclcVGX/WhUkdkATwhaK1X1JtiNrr2EoYJ+diV3vj4v6OC5yCeSu+yW13SYJep"

	// swaggerInit is the page's only inline script. validatorUrl null: no badge request to validator.swagger.io
	// (which would tell that site the panel's address).
	swaggerInit = `SwaggerUIBundle({url: "/api/openapi.json", dom_id: "#swagger-ui", validatorUrl: null})`
)

// swaggerHTML is the /docs page: the two pinned files with their hashes, and the inline start-up line.
const swaggerHTML = `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Fairy API</title>
<link rel="stylesheet" href="` + swaggerCSS + `" integrity="` + swaggerCSSHash + `" crossorigin="anonymous" referrerpolicy="no-referrer"></head>
<body><div id="swagger-ui"></div>
<script src="` + swaggerJS + `" integrity="` + swaggerJSHash + `" crossorigin="anonymous" referrerpolicy="no-referrer"></script>
<script>` + swaggerInit + `</script></body></html>`

// docsCSP is the Content-Security-Policy of exactly the /docs page (every other page has the stricter CSP,
// which allows nothing from other hosts). Scripts: only the pinned bundle and the one inline line above, by
// its hash; nothing else can run, whatever the document or the bundle asks for. Styles: the pinned stylesheet,
// plus inline styles, which Swagger UI sets on its elements. Requests: only back to the panel, for
// /api/openapi.json and "Try it out". Images and fonts: the panel and data: URLs (the stylesheet embeds its
// icons). No frames, no forms, no <base>.
var docsCSP = "default-src 'none'; script-src " + swaggerJS + " '" + inlineScriptHash(swaggerInit) + "'; " +
	"style-src " + swaggerCSS + " 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; connect-src 'self'; " +
	"base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// inlineScriptHash is the CSP source that allows exactly this inline script.
func inlineScriptHash(script string) string {
	sum := sha256.Sum256([]byte(script))
	return "sha256-" + base64.StdEncoding.EncodeToString(sum[:])
}

func (s *Server) docsRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/openapi.json", s.h(func(c *reqCtx) error {
		if _, err := c.view(); err != nil {
			return err
		}
		c.json(200, openAPI(s.Version))
		return nil
	}))
	m.HandleFunc("GET /docs", s.h(func(c *reqCtx) error {
		// Redirects and refusals keep the panel's policy (set for every answer); only the page itself, below,
		// replaces it with docsCSP.
		if c.r.Header.Get("Authorization") == "" && c.sessionUser() == nil {
			c.redirect("/auth/login?next=/docs")
			return nil
		}
		if _, err := c.requireSession(); err != nil { // a browser session only, as before (no API tokens)
			return err
		}
		if _, g, _ := c.grant(); g.Pending() { // signed in but without a role: no data, and no third-party script either
			return c.errorPage(403, "Waiting for access", "The API documentation is for people with a role. "+
				"Ask an admin to give you one on the Users page.", "/")
		}
		c.flush()
		h := c.w.Header()
		h.Set("Content-Security-Policy", docsCSP)
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Cache-Control", "no-store")
		_, _ = c.w.Write([]byte(swaggerHTML))
		return nil
	}))
}
