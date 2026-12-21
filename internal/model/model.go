// Package model holds the JSON API types. Field names and shapes match the Python prototype exactly, so the
// embedded frontend (and any scripts using the API) work unchanged. Nullable fields are pointers (JSON null);
// lists are never null (see Normalize).
package model

import (
	"reflect"
	"time"

	"github.com/n3ptune-cpu/Fairy-agent/pkg/power"
)

// P returns a pointer to v (for optional fields).
func P[T any](v T) *T { return &v }

// Deref returns *p, or the zero value ("" for strings) when p is nil.
func Deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}

// Temperature is one temperature sensor.
type Temperature struct {
	Sensor    string   `json:"sensor"`
	Label     *string  `json:"label"`
	CurrentC  float64  `json:"current_c"`
	HighC     *float64 `json:"high_c"`
	CriticalC *float64 `json:"critical_c"`
}

// Fan is one fan's speed.
type Fan struct {
	Name string  `json:"name"`
	RPM  float64 `json:"rpm"`
}

// Voltage is one voltage sensor.
type Voltage struct {
	Name  string  `json:"name"`
	Volts float64 `json:"volts"`
}

// Disk is one mounted filesystem.
type Disk struct {
	Mount  string  `json:"mount"`
	FSType *string `json:"fstype"`
	Used   int64   `json:"used"`
	Total  int64   `json:"total"`
}

// Gpu is one graphics card.
type Gpu struct {
	Name        string   `json:"name"`
	Vendor      string   `json:"vendor"` // nvidia | amd | intel | other
	UtilPercent *float64 `json:"util_percent"`
	VRAMUsed    *int64   `json:"vram_used"`
	VRAMTotal   *int64   `json:"vram_total"`
	TempC       *float64 `json:"temp_c"`
	PowerW      *float64 `json:"power_w"`
	Source      string   `json:"source,omitempty"` // "windows": Windows' own GPU counters (no temperature or watts); "amd": plus AMD's ADL
}

// PowerSensor is one named power reading from an agent.
type PowerSensor struct {
	Name  string  `json:"name"`
	Watts float64 `json:"watts"`
}

// ComponentPower is what an agent measures inside the host (CPU package, GPU, battery, BMC).
type ComponentPower struct {
	CPUPackageW  *float64      `json:"cpu_package_w"`
	GPUW         *float64      `json:"gpu_w"`
	BatteryW     *float64      `json:"battery_w"`
	BatteryState *string       `json:"battery_state"`
	BMCW         *float64      `json:"bmc_w"`
	BMCNote      *string       `json:"bmc_note"`
	Sensors      []PowerSensor `json:"sensors"`
	Source       []string      `json:"source"`
}

// Battery is a laptop's battery as its agent reports it (nil for machines without one). PowerW is the battery's
// draw while discharging (then effectively the whole machine's draw), negative while charging.
type Battery struct {
	Percent        *float64 `json:"percent"`
	State          string   `json:"state"` // charging | discharging | full | idle | unknown
	ACOnline       *bool    `json:"ac_online"`
	PowerW         *float64 `json:"power_w"`
	TimeRemainingS *int64   `json:"time_remaining_s"`
	HealthPct      *float64 `json:"health_pct"`
}

// Hardware is the host's DMI / board information; Display is the readable "vendor model".
type Hardware struct {
	SystemVendor *string `json:"system_vendor"`
	SystemModel  *string `json:"system_model"`
	BoardVendor  *string `json:"board_vendor"`
	BoardModel   *string `json:"board_model"`
	BIOSVersion  *string `json:"bios_version"`
	Display      *string `json:"display"`
}

// OSIcon is the mark the page draws for a host's operating system (normalise.OSIcon): Key names one of the marks
// in static/osicons.js ("windows11", "windows10", "windows", "proxmox", "ubuntu", "debian", ..., "linux" for any
// other distribution, "macos"), Name is the system's short name ("Windows 11", "Ubuntu", "Proxmox VE").
type OSIcon struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// Helper is the Windows agent's elevated helper (Fairy-agent v0.5.0+): a separate LocalSystem service,
// "fairy-agent-helper", with no network access, that reads Core Temp and the BMC's sensors, drives the fans (with
// the agent's temperature watchdog), runs power actions and installs updates, while the agent itself runs as an
// unprivileged account. Linux agents and older agents send no helper block (System.Helper is nil).
type Helper struct {
	State    string     `json:"state"`   // running | stopped | starting | not_installed | error | unknown
	Needed   bool       `json:"needed"`  // this host uses something only the helper can do
	Version  string     `json:"version"` // of the running helper ("" while it does not run)
	Since    *time.Time `json:"since"`   // in the current state since
	Watchdog bool       `json:"watchdog"`
	Features []string   `json:"features"` // what it does on this host: coretemp | ipmi | fans | power (| update)
	Error    string     `json:"error"`
	// Paused is the helper's readings this host normally shows that are missing because the helper is not
	// running: coretemp (Core Temp), ipmi (BMC sensors), fans (fan control). Empty while it runs; only groups this
	// host actually had while the helper ran (or that the agent marks as helper_stopped) are listed.
	Paused []string `json:"paused"`
}

// Approval is a machine's own check of passkey approvals (Fairy-agent's "approval" block of /metrics; release
// item 1.1). While State is "required" the machine runs a fan change, a shutdown / restart / sleep or an
// update of its agent only together with an approval it verifies itself, offline, against the Pocket ID key
// it has pinned. Agents from before this feature send no block (System.Approval is nil), and for those, and
// for "off", control works as it always did. Nothing in it is a secret.
type Approval struct {
	State      string `json:"state"`       // off | required | broken | unknown
	EnforcedBy string `json:"enforced_by"` // helper (Windows: the LocalSystem helper) | agent | ""
	Proto      int    `json:"proto"`       // the scheme's version (this panel knows 2: every approval names its machine)
	// The rest is what the machine trusts, set while State is required.
	Issuer        string        `json:"issuer"`
	ClientID      string        `json:"client_id"`
	Keys          []ApprovalKey `json:"keys"`
	Users         int           `json:"users"`           // how many users may approve (their ids are not sent)
	FanWindowS    *int          `json:"fan_window_s"`    // after an approved fan change, more fan changes need none for this long
	BootShutdownS *int          `json:"boot_shutdown_s"` // one shutdown without approval this soon after boot (0: off)
	Error         string        `json:"error"`           // why the trust file cannot be used (broken), or the state is unknown
	// AgentChecks: on a machine whose helper enforces, the requests the agent carries out and checks itself.
	AgentChecks []string `json:"agent_checks"`
	AgentError  string   `json:"agent_error"` // why that check of the agent's cannot be used
	// SetBy and SetAt: how and when the machine's trust came to be ("panel": a first-time set over the network;
	// "admin": helper-trust set on the machine). Agents from before 2026-11-12 send neither.
	SetBy string `json:"set_by,omitempty"`
	SetAt string `json:"set_at,omitempty"`
	// MachineID is the machine id the block shows. It is never in an answer of the panel's API: an admin in a
	// browser sees it on the approval page, nobody else does. TrustHash likewise (the hash of what it trusts).
	MachineID string `json:"-"`
	TrustHash string `json:"-"`
	// Binding is the panel's own decision about which machine this is (internal/approval, binding.go): ""
	// (in order), "changed", "duplicate", "vanished", "too_old", "no_record", "unreadable". While it is not
	// "", the panel asks the machine for no approval.
	Binding string `json:"binding,omitempty"`
	// BindingWith: for "duplicate", the names of the other hosts that have the same machine id. BindingHeld:
	// those of them that keep that id (an admin accepted it there, or they have it on record and this host
	// does not): this host then gets no approval until it shows an id of its own, and its id cannot be
	// accepted here. Names only, never an id.
	BindingWith []string `json:"binding_with,omitempty"`
	BindingHeld []string `json:"binding_held,omitempty"`
	// BindingWithIDs and BindingHeldIDs are the agent ids behind BindingWith and BindingHeld, in the same
	// order. Never in an answer: the panel uses them to leave out the name of a host that the reader may not
	// see (a viewer of another site, a site-limited API token; audit 6, r4-p3-01).
	BindingWithIDs []string `json:"-"`
	BindingHeldIDs []string `json:"-"`
	// LastKnown: the machine has not answered since the panel started; State is what it last said, from the
	// panel's record.
	LastKnown bool `json:"last_known,omitempty"`
	// Runs is 1 when whoever checks on this machine takes the ticket and the confirmation of an "Update
	// unpowered hosts" run (Fairy-agent v0.9.0, api.ApprovalRuns); 0: it does not, or did not say. While the
	// machine is silent it is what the panel has on record for it.
	Runs int `json:"runs,omitempty"`
	// Run is the run the machine says it is armed for or confirmed in, or the one that ended last in its
	// present boot (nil: it names none). It is the machine's own word, read from its latest answer.
	Run *ApprovalRun `json:"run,omitempty"`
}

// ApprovalRun is the "run" of a machine's approval block (Fairy-agent api.RunStatus).
type ApprovalRun struct {
	ID    string `json:"id"`    // the run's id, 16 lower-case hex characters
	State string `json:"state"` // armed | confirmed | off_pending | cancelled | done
	// OffAt (armed): when the machine begins to switch itself off; (off_pending): when its countdown ends.
	// Unix seconds by the machine's own clock; 0: not given.
	OffAt int64 `json:"off_at,omitempty"`
}

// ApprovalKey is one Pocket ID signing key a machine has pinned.
type ApprovalKey struct {
	Kid        string `json:"kid"`
	Alg        string `json:"alg"`
	Thumbprint string `json:"thumbprint"` // RFC 7638 SHA-256 thumbprint, 43 characters
}

// PowerPending is a scheduled (cancellable) shutdown or reboot.
type PowerPending struct {
	Action      string    `json:"action"` // shutdown | reboot
	At          time.Time `json:"at"`
	DelayS      int       `json:"delay_s"`
	RequestedBy *string   `json:"requested_by"`
}

// System is one host, node or guest as the API and UI show it.
//
// ParentID is a guest's node, as that node's system id. A guest is matched to its node by this, never by Parent
// (the node's name in Proxmox, for people) or by the name the panel shows for the node.
type System struct {
	ID                 string          `json:"id"`
	Name               string          `json:"name"`
	Kind               string          `json:"kind"`   // node | qemu | lxc | agent
	Source             string          `json:"source"` // proxmox | agent
	Parent             *string         `json:"parent"`
	ParentID           *string         `json:"parent_id"`
	ClusterID          *string         `json:"cluster_id"`
	Cluster            *string         `json:"cluster"`
	VMID               *int            `json:"vmid"`
	Status             string          `json:"status"` // online | offline | stopped | stale | paused
	CPUPercent         *float64        `json:"cpu_percent"`
	Cores              *int            `json:"cores"`
	MemUsed            *int64          `json:"mem_used"`
	MemTotal           *int64          `json:"mem_total"`
	DiskUsed           *int64          `json:"disk_used"`
	DiskTotal          *int64          `json:"disk_total"`
	Disks              []Disk          `json:"disks"`
	NetRxBps           *float64        `json:"net_rx_bps"`
	NetTxBps           *float64        `json:"net_tx_bps"`
	UptimeS            *int64          `json:"uptime_s"`
	OS                 *string         `json:"os"`
	Platform           *string         `json:"platform"`
	OSIcon             *OSIcon         `json:"os_icon"`  // from kind, platform and os; null: not known
	LoadAvg            []float64       `json:"load_avg"` // may be null
	Temps              []Temperature   `json:"temps"`
	Fans               []Fan           `json:"fans"`
	Voltages           []Voltage       `json:"voltages"`
	GuestGPUAgentID    string          `json:"-"` // agent that supplied a linked guest's GPU readings
	GPUs               []Gpu           `json:"gpus"`
	PowerW             *float64        `json:"power_w"`
	ComponentPower     *ComponentPower `json:"component_power"`
	Battery            *Battery        `json:"battery"`
	UPS                []string        `json:"ups"`
	FanControl         bool            `json:"fan_control"`
	ProcessesAvailable bool            `json:"processes_available"`
	Group              *string         `json:"group"`
	Owner              *string         `json:"owner"`
	Tags               []string        `json:"tags"`
	DWServiceURL       *string         `json:"dwservice_url"`
	LastSeen           *time.Time      `json:"last_seen"`
	Error              *string         `json:"error"`
	UpdatedAt          *time.Time      `json:"updated_at"`
	Hardware           *Hardware       `json:"hardware"`
	// CustomModel is the model name an admin set for this host in the panel (null: none). The page shows it
	// in place of Hardware.Display, which stays what the machine reports.
	CustomModel  *string       `json:"custom_model"`
	CPUModel     *string       `json:"cpu_model"`
	PowerPending *PowerPending `json:"power_pending"`
	// Sleep is what the host's agent says about sleep (nil: the agent does not say, older than v0.4.2):
	// true, or false with SleepNote saying why. Not copied onto a Proxmox node an agent runs on.
	Sleep     *bool   `json:"sleep,omitempty"`
	SleepNote *string `json:"sleep_note,omitempty"`
	// Uninstall: the host's agent offers "Uninstall agent" (its features.uninstall: uninstall.enabled in its own
	// config.yaml, Fairy-agent 0.11.0). The menu item shows only then; the machine still decides.
	Uninstall          bool   `json:"uninstall,omitempty"`
	ProxmoxGuestID     string `json:"proxmox_guest_id,omitempty"`
	PlatformProfile    bool   `json:"platform_profile,omitempty"`
	FanFloor           bool   `json:"fan_floor,omitempty"`
	DesktopNotifyAgent string `json:"desktop_notify_agent,omitempty"`
	DesktopLockAgent   string `json:"desktop_lock_agent,omitempty"`
	// Helper is the Windows agent's elevated helper (nil: Linux, or an agent older than v0.5.0).
	Helper *Helper `json:"helper,omitempty"`
	// Approval is the machine's own check of passkey approvals (nil: an agent from before it, or none).
	Approval *Approval `json:"approval,omitempty"`
	// PowerHelperReason: the agent's power actions are unavailable because its helper is not running
	// ("helper_stopped" / "helper_error"; power_control.available false). Internal: decides the power menu.
	PowerHelperReason string `json:"-"`
	// Asleep: offline because the panel sent it to sleep (until it is seen online again).
	Asleep bool `json:"asleep,omitempty"`
	// MachineOn: the host's agent gave no usable answer to the latest poll (the host is stale or offline), but
	// the machine itself took part in it; this is what showed that ("the machine refused the connection", "its
	// address answered: http 401", ...: the poller's sign of life, which also keeps the machine from counting as
	// off for "Update unpowered hosts"). Empty: it answers, or nothing at all came back.
	MachineOn string `json:"machine_on,omitempty"`
	// BMCRelayTargets: the bmc_relay target ids this agent reports (nil: no relay, or older than v0.4.2).
	// Internal: decides whether "Power on (via BMC)" is offered for the machines it can wake.
	BMCRelayTargets []string `json:"-"`
	PowerActions    []string `json:"power_actions"`
	PollIntervalS   *float64 `json:"poll_interval_s"`
	PollMode        string   `json:"poll_mode"` // default | override | paused
	Boosted         bool     `json:"boosted"`
}

// SystemList is GET /api/systems.
type SystemList struct {
	GeneratedAt time.Time `json:"generated_at"`
	Systems     []System  `json:"systems"`
}

// Process is one row of an agent's process list.
type Process struct {
	PID         int      `json:"pid"`
	Name        *string  `json:"name"`
	Username    *string  `json:"username"`
	Status      *string  `json:"status"`
	CPUPercent  *float64 `json:"cpu_percent"`
	RSS         *int64   `json:"rss"`
	MemPercent  *float64 `json:"mem_percent"`
	GPUMem      *int64   `json:"gpu_mem"`
	GPUMemByGPU []int64  `json:"gpu_mem_by_gpu"` // may be null
	CreateTime  *float64 `json:"create_time"`
	Cmdline     *string  `json:"cmdline"`
}

// ProcessList is GET /api/systems/{id}/processes.
type ProcessList struct {
	SystemID       string    `json:"system_id"`
	DisabledByHost bool      `json:"disabled_by_host"`
	SampledAt      *float64  `json:"sampled_at"`
	Sort           string    `json:"sort"`
	TotalProcesses *int      `json:"total_processes"`
	Processes      []Process `json:"processes"`
}

// PowerReading is one measurement of a power source (defined with the sources in fairy-agent's pkg/power).
type PowerReading = power.Reading

// PowerSourceState is one power source (configured or relayed by an agent) with its latest readings.
type PowerSourceState struct {
	ID             string         `json:"id"`
	Type           string         `json:"type"`
	Name           string         `json:"name"`
	Status         string         `json:"status"` // ok | stale | unreachable
	IncludeInTotal bool           `json:"include_in_total"`
	Readings       []PowerReading `json:"readings"`
	LastSuccess    *time.Time     `json:"last_success"`
	Error          *string        `json:"error"`
	NextAttemptInS *float64       `json:"next_attempt_in_s"`
	Via            *string        `json:"via"`
	// SystemID is the row the source is linked to (power_links, `system:`, system_hint: self), as the id of
	// the row that machine is shown as right now. Its readings name the same row; this one is also there
	// when the source has no reading (it failed for longer than offline_after), so that the link, and with
	// it who may see the source and where its error is shown, does not go away with the last reading.
	SystemID *string `json:"system_id,omitempty"`
	// OwnHint: the agent that relays the source says it is its own machine's (system_hint: self in the agent's
	// config), at its last answer. It is what the agent SAYS, whatever the source is linked to (a link in the
	// panel's entry wins over it): "Edit host" asks it, so that it need not guess it from SystemID, which is
	// the link as it was at that answer. Not part of any answer of the API.
	OwnHint bool `json:"-"`
	// Sockets are the sockets of a plug that the agent's own Home Assistant knows (Fairy-agent v0.10.0 on), as
	// the agent relays them. Left out when the source has none.
	Sockets []PowerSocket `json:"sockets,omitempty"`
	// SocketsHidden is how many sockets of the plug this answer leaves out, because they feed a row its viewer
	// may not see (internal/web, plug.go). Left out when it is none; never set in what the manager keeps.
	SocketsHidden int `json:"sockets_hidden,omitempty"`
}

// PowerSocket is one socket of a plug: its state, and whether it can be switched from this panel.
//
// ID, Name, State, Tag and Error are the agent's, cleaned and bounded (power.Manager). Switchable and Why start
// as the agent's too: whether its own config.yaml lets the socket be switched (switching is turned on only
// there, never from a browser), and the reason when it does not. The panel's answers (GET /api/power, the
// stream) lay the panel's own rules over them and add SystemID and Lock (internal/web, plug.go): a socket is
// then "switchable" only when the agent says so and nothing in the panel stands in the way.
type PowerSocket struct {
	ID   string `json:"id"`   // unique in its source: 1-16 lower-case letters, digits and dashes
	Name string `json:"name"` // what the machine's config calls it (it should say what is plugged in)
	// State is on, off, unavailable (Home Assistant does not reach the socket) or unknown.
	State      string `json:"state"`
	Switchable bool   `json:"switchable"`
	// Why says why it cannot be switched ("" when it can): one of the agent's words (switching_off,
	// not_allowed, feeds_self, no_token, approval_off, approval_unavailable) or one of the Socket... words
	// below.
	Why string `json:"why,omitempty"`
	// Tag stands for the socket as the machine describes it now (its name and its switch). A switch request
	// carries it back, and the machine refuses a request whose tag is not the socket's any more. Only admins
	// get it.
	Tag string `json:"tag,omitempty"`
	// Error is the agent's short fixed text when the state could not be read.
	Error *string `json:"error,omitempty"`
	// SystemID is the row the socket feeds, as the id of the row that machine is shown as now: socket_links in
	// the panel's entry of the agent, or, for the only socket of a plug, the plug's own link. Left out: linked
	// to nothing (or to a row the viewer does not see).
	SystemID *string `json:"system_id,omitempty"`
	// Note is the sentence for Why, with the name of the machine that reads the plug in it: what the page
	// shows behind the socket's lock. Only admins get it.
	Note string `json:"note,omitempty"`
	// Lock is set when the panel itself never switches this socket, in either direction, because of what it
	// feeds, or because it cannot tell what it feeds: SocketLockAgent, SocketLockHomeAssistant,
	// SocketLockHAUnknown, SocketLockHAUnset, SocketLockPanel or SocketLockLinkUnknown. Why is then the same
	// word. One lock holds for "off" alone, SocketLockPanelUnknown: a socket that is on has it, and can then
	// not be switched (off); a socket that is off does not, and can be switched on.
	Lock string `json:"lock,omitempty"`
}

// The panel's own reasons why a socket cannot be switched (PowerSocket.Why), next to the agent's.
const (
	// SocketNotSwitchable: the agent says it cannot be switched, with no reason or one this panel does not know.
	SocketNotSwitchable = "not_switchable"
	// SocketNoTag: the agent's row has no tag of the right form, so no request can name the socket.
	SocketNoTag = "no_tag"
	// SocketAgentUnreachable: the agent that reads the plug does not answer; the socket's state is not known.
	SocketAgentUnreachable = "agent_unreachable"
	// SocketNoControl: the panel holds no control token for the agent that reads the plug.
	SocketNoControl = "no_control"
	// SocketReadOnly: the viewer is no admin (or control is switched off): the state is shown, no switch.
	SocketReadOnly = "read_only"
	// SocketLockAgent: the socket feeds the machine that reads the plugs (the agent's own row, or the Proxmox
	// node it runs on). A socket that is linked to a guest feeds the guest's node: that holds for this lock, for
	// Home Assistant's and for the panel's.
	SocketLockAgent = "reads_plugs"
	// SocketLockHomeAssistant: the socket feeds the machine Home Assistant runs on (home_assistant_system).
	SocketLockHomeAssistant = "home_assistant"
	// SocketLockHAUnknown: home_assistant_system is set and no row has that id now (a typing mistake, or a row
	// the panel has not heard of yet), so the panel cannot tell which socket feeds Home Assistant: it then
	// switches no socket of that agent at all, as without the key.
	SocketLockHAUnknown = "home_assistant_unknown"
	// SocketLockHAUnset: the panel's entry of the agent that reads the plug has no home_assistant_system, so the
	// panel does not know which machine that agent's Home Assistant runs on and cannot lock the socket that
	// feeds it. It then switches no socket of that agent at all (a host added with Add host has no such key
	// yet: its sockets are locked this way).
	SocketLockHAUnset = "home_assistant_unset"
	// SocketLockPanel: the socket feeds the machine this panel runs on (panel_hosts).
	SocketLockPanel = "panel"
	// SocketLockLinkUnknown: the socket is linked to an id that no row has now (a typing mistake in
	// socket_links, or a row the panel has not heard of yet), or to a guest whose node has no row. The panel
	// cannot tell which machine hangs on it, so none of its other locks and no question about a running machine
	// can be trusted for it.
	SocketLockLinkUnknown = "link_unknown"
	// SocketLockPanelUnknown: panel_hosts names an id the panel cannot follow to a machine right now: no row
	// has it (a guest of a Proxmox API that has not answered since the panel started, a typing mistake), the
	// node under it has none, the id names two things, or links_to leads back or over too many agents. The
	// panel then does not know which machine it runs on, and switches no socket OFF, of any agent: any of them
	// could be the one that powers the panel. "On" is not held back. It ends when the row is there, or when
	// panel_hosts or the entry that is wrong is corrected: the socket's sentence says which it is.
	SocketLockPanelUnknown = "panel_unknown"
)

// PowerOverview is GET /api/power.
type PowerOverview struct {
	GeneratedAt time.Time          `json:"generated_at"`
	TotalW      *float64           `json:"total_w"`
	Sources     []PowerSourceState `json:"sources"`
}

// PowerPoint is one history sample: the total and each source's watts.
type PowerPoint struct {
	T       time.Time           `json:"t"`
	TotalW  *float64            `json:"total_w"`
	Sources map[string]*float64 `json:"sources"`
}

// PowerHistory is GET /api/power/history.
type PowerHistory struct {
	IntervalS float64      `json:"interval_s"`
	Points    []PowerPoint `json:"points"`
}

// SourceStatus is the health of one polled source (a Proxmox cluster or an agent).
type SourceStatus struct {
	Name        string     `json:"name"`
	OK          bool       `json:"ok"`
	LastSuccess *time.Time `json:"last_success"`
	LastError   *string    `json:"last_error"`
	LatencyMS   *float64   `json:"latency_ms"`
}

// ClusterTotals sums up one Proxmox cluster (or standalone host).
type ClusterTotals struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Standalone    bool     `json:"standalone"`
	Group         *string  `json:"group"`
	Owner         *string  `json:"owner"`
	NodesOnline   int      `json:"nodes_online"`
	NodesTotal    int      `json:"nodes_total"`
	Cores         int      `json:"cores"`
	CPUPercent    *float64 `json:"cpu_percent"`
	MemUsed       int64    `json:"mem_used"`
	MemTotal      int64    `json:"mem_total"`
	GuestsRunning int      `json:"guests_running"`
	GuestsTotal   int      `json:"guests_total"`
}

// HostTotals adds up every host a viewer may see: all Proxmox nodes of all clusters plus the agent hosts that
// are not merged into a node (nor run inside a guest). Only online hosts count towards cores, CPU and memory.
type HostTotals struct {
	Hosts       int      `json:"hosts"`
	HostsOnline int      `json:"hosts_online"`
	Cores       int      `json:"cores"`
	CPUPercent  *float64 `json:"cpu_percent"`
	MemUsed     int64    `json:"mem_used"`
	MemTotal    int64    `json:"mem_total"`
}

// Counts are the systems per status.
type Counts struct {
	Total   int `json:"total"`
	Online  int `json:"online"`
	Offline int `json:"offline"`
	Stopped int `json:"stopped"`
	Stale   int `json:"stale"`
	Paused  int `json:"paused"`
}

// ControlState says who turned control off, when and why (the kill switch).
type ControlState struct {
	By     string    `json:"by"`
	At     time.Time `json:"at"`
	Reason string    `json:"reason"`
}

// Summary is GET /api/summary.
type Summary struct {
	ControlDisabled *ControlState   `json:"control_disabled"`
	GeneratedAt     time.Time       `json:"generated_at"`
	Cluster         *ClusterTotals  `json:"cluster"`
	Clusters        []ClusterTotals `json:"clusters"`
	Totals          HostTotals      `json:"totals"`
	Counts          Counts          `json:"counts"`
	ByKind          map[string]int  `json:"by_kind"`
	Sources         []SourceStatus  `json:"sources"`
}

// User is the signed-in user (session), the API token's identity, or the demo user.
type User struct {
	Sub               string   `json:"sub"`
	Name              *string  `json:"name"`
	PreferredUsername *string  `json:"preferred_username"`
	Email             *string  `json:"email"`
	EmailVerified     bool     `json:"email_verified,omitempty"` // the IdP's email_verified claim was true
	Picture           *string  `json:"picture"`
	Groups            []string `json:"groups"`
	Auth              string   `json:"auth"` // session | token | demo
	TokenName         *string  `json:"token_name"`
	TokenScope        *string  `json:"token_scope"`
	TokenOwner        *string  `json:"token_owner"`
}

// Me is GET /api/me.
type Me struct {
	User
	// ShownAs is how the panel names this person to everybody: the account's user name, or the words that stand
	// for an address or a name when it has none. (name and email above are the caller's own, for their eyes.)
	ShownAs         string        `json:"shown_as"`
	CanControl      bool          `json:"can_control"`
	Demo            bool          `json:"demo"`
	ControlDisabled *ControlState `json:"control_disabled"`
	StepUpWindowS   int           `json:"step_up_window_s"`
	AuthAgeS        *float64      `json:"auth_age_s"`
	// Role is admin, viewer or pending (signed in, waiting for an admin to give access). Sites are the sites a
	// viewer sees; AllSites is true for admins (and read tokens without a site list).
	Role           string   `json:"role"`
	Sites          []string `json:"sites"`
	AllSites       bool     `json:"all_sites"`
	CanManageUsers bool     `json:"can_manage_users"`
	// Demo mode only: the role being previewed ("admin", "viewer:Bob", ...) and the choices.
	DemoView  string   `json:"demo_view,omitempty"`
	DemoViews []string `json:"demo_views,omitempty"`
	// PendingResult is the outcome of an action the panel ran right after a step-up sign-in (shown once).
	PendingResult *PendingResult `json:"pending_result,omitempty"`
	// Docs: the panel serves /docs (enable_docs: true). The page shows its "API docs" link only then.
	Docs bool `json:"docs"`
	// ApprovalClient: the panel has the Pocket ID client for approvals a machine verifies itself (approval: in
	// config.yaml). Without it, a machine that requires them cannot be controlled from here.
	ApprovalClient bool `json:"approval_client"`
}

// PendingResult is what happened to the action that waited for a step-up sign-in.
type PendingResult struct {
	Label   string `json:"label"`
	OK      bool   `json:"ok"`
	Status  int    `json:"status"`
	Message string `json:"message"`
	Path    string `json:"path"`
	Ref     string `json:"ref,omitempty"` // the id of what the action made (an Add host), if any
	// Items: for an action about several machines (Update all), one line per machine with what happened
	// there. The page shows Message and keeps the lines behind it until they are closed.
	Items []string `json:"items,omitempty"`
	// Warn: the action was taken and its result is not known to be the one asked for (a plug's socket that
	// was sent the request and does not show the new state yet). The page shows Message as a warning.
	Warn bool `json:"warn,omitempty"`
	// Code is the code of the action's refusal, when it has one the page has words of its own for (a plug's
	// socket: "situation_changed").
	Code string `json:"code,omitempty"`
}

// FanEvent is one entry of the agent's fan log (mode changes, watchdog).
type FanEvent struct {
	T      float64 `json:"t"`
	Action string  `json:"action"`
	Detail string  `json:"detail"`
}

// FanStatus is GET /api/systems/{id}/fan.
type FanStatus struct {
	SystemID    string         `json:"system_id"`
	Enabled     bool           `json:"enabled"`
	Vendor      *string        `json:"vendor"`
	Mode        *string        `json:"mode"`
	Error       *string        `json:"error"`
	Overridden  bool           `json:"overridden"`
	Duty        map[string]int `json:"duty"`
	MinDuty     *int           `json:"min_duty"`
	MaxTempC    *float64       `json:"max_temp_c"`
	AutoMode    *string        `json:"auto_mode"`         // the agent's fan_control.auto_mode (nil: older agent)
	Unsupported []string       `json:"unsupported_modes"` // modes this board's BMC refused (empty: none, or older agent)
	// Available is false while the agent cannot reach the fans (Fairy-agent v0.5.0 on Windows: its elevated
	// helper is not running; Reason says why). nil: older agents, which do not say.
	Available *bool      `json:"available,omitempty"`
	Reason    string     `json:"reason,omitempty"` // helper_stopped | helper_error
	Fans      []Fan      `json:"fans"`
	Events    []FanEvent `json:"events"`
}

// ControlResult is the answer to a fan write: the agent's reply passed through.
type ControlResult struct {
	OK     bool           `json:"ok"`
	Result map[string]any `json:"result"`
}

// UpsState is one UPS.
type UpsState struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	UpsName         string     `json:"ups_name"`
	Via             *string    `json:"via"`
	Status          string     `json:"status"`
	Stale           bool       `json:"stale"`
	Flags           []string   `json:"flags"`
	StatusRaw       *string    `json:"status_raw"`
	BatteryCharge   *float64   `json:"battery_charge"`
	BatteryRuntimeS *int       `json:"battery_runtime_s"`
	BatteryVoltage  *float64   `json:"battery_voltage"`
	LoadPercent     *float64   `json:"load_percent"`
	Watts           *float64   `json:"watts"`
	WattsEstimated  bool       `json:"watts_estimated"`
	NominalW        *float64   `json:"nominal_w"`
	InputVoltage    *float64   `json:"input_voltage"`
	OutputVoltage   *float64   `json:"output_voltage"`
	InputFrequency  *float64   `json:"input_frequency"`
	Model           *string    `json:"model"`
	Mfr             *string    `json:"mfr"`
	Serial          *string    `json:"serial"`
	BatteryDate     *string    `json:"battery_date"`
	TestResult      *string    `json:"test_result"`
	TransferReason  *string    `json:"transfer_reason"`
	OnBatterySince  *time.Time `json:"on_battery_since"`
	Powers          []string   `json:"powers"`
	LastSeen        *time.Time `json:"last_seen"`
	Error           *string    `json:"error"`
}

// UpsEvent is a UPS transition (on battery, power restored, low battery, ...).
type UpsEvent struct {
	Seq       int       `json:"seq"`
	T         time.Time `json:"t"`
	UpsID     string    `json:"ups_id"`
	UpsName   string    `json:"ups_name"`
	Kind      string    `json:"kind"`
	Severity  string    `json:"severity"`
	Message   string    `json:"message"`
	StatusRaw *string   `json:"status_raw"`
}

// UpsPoint is one UPS history sample.
type UpsPoint struct {
	T        time.Time `json:"t"`
	Charge   *float64  `json:"charge"`
	Load     *float64  `json:"load"`
	Watts    *float64  `json:"watts"`
	RuntimeS *int      `json:"runtime_s"`
}

// UpsOverview is GET /api/ups.
type UpsOverview struct {
	GeneratedAt time.Time             `json:"generated_at"`
	UPS         []UpsState            `json:"ups"`
	History     map[string][]UpsPoint `json:"history"`
}

// PollJob describes one polling job that feeds a system.
type PollJob struct {
	Job             string   `json:"job"`
	DefaultS        float64  `json:"default_s"`
	FloorS          float64  `json:"floor_s"`
	EffectiveS      *float64 `json:"effective_s"`
	Clamped         bool     `json:"clamped"`
	Boosted         bool     `json:"boosted"`
	Paused          bool     `json:"paused"`
	Shared          bool     `json:"shared"`
	Runs            int      `json:"runs"`
	SkippedOverlaps int      `json:"skipped_overlaps"`
	LastDurationMS  *float64 `json:"last_duration_ms"`
}

// PollStatus is GET /api/systems/{id}/poll.
type PollStatus struct {
	SystemID     string    `json:"system_id"`
	Mode         string    `json:"mode"`
	RequestedS   *float64  `json:"requested_s"`
	EffectiveS   *float64  `json:"effective_s"`
	Boosted      bool      `json:"boosted"`
	BoostEnabled bool      `json:"boost_enabled"`
	Jobs         []PollJob `json:"jobs"`
	Note         *string   `json:"note"`
}

// PowerActionCap is one power action of a system: whether it is available (or why not) and how to confirm it.
type PowerActionCap struct {
	Action    string  `json:"action"`
	Available bool    `json:"available"`
	Via       *string `json:"via"`
	ViaLabel  *string `json:"via_label"`
	Reason    *string `json:"reason"`
	Confirm   string  `json:"confirm"` // none | click | typed
	Delayed   bool    `json:"delayed"`
}

// PowerCaps is GET /api/systems/{id}/power.
type PowerCaps struct {
	SystemID   string           `json:"system_id"`
	Name       string           `json:"name"`
	Actions    []PowerActionCap `json:"actions"`
	Pending    *PowerPending    `json:"pending"`
	KillsPanel bool             `json:"kills_panel"`
	// PanelUnknown: the panel cannot tell which machine it runs on (it cannot follow an id of panel_hosts to
	// a machine right now), and this row is a host (a node, an agent's machine): it may be the panel's.
	// Warning says so, with the reason, and a reboot asks for the typed name as on a row with KillsPanel.
	PanelUnknown bool    `json:"panel_unknown"`
	Warning      *string `json:"warning"`
}

// PowerResult is the answer to POST /api/systems/{id}/power.
type PowerResult struct {
	SystemID string        `json:"system_id"`
	Action   string        `json:"action"`
	Via      string        `json:"via"`
	Pending  *PowerPending `json:"pending"`
	Message  string        `json:"message"`
}

// AuditPage is one page of GET /api/audit, newest entry first.
//
// Entries are the audit-log lines as written (see audit.Entry) plus "id", the entry's byte offset, and "who":
// how the panel names the person of the entry (the user name; the Audit page shows it first). They stay generic
// maps so that lines written by older versions, with other keys, are passed through unchanged.
//
// Private are the e-mail addresses and names of the known accounts. The Audit page draws them as dots wherever
// an entry holds one (its actor, its target, its details), until the admin clicks it. It is for an admin in a
// browser: an API token gets an empty list.
type AuditPage struct {
	Entries []map[string]any `json:"entries"`
	Next    *int64           `json:"next"` // pass as ?before= for the next page; null on the last page
	Private []string         `json:"private"`
}

// Normalize replaces nil slices and maps with empty ones (recursively), so JSON never has `null` where the
// frontend expects a list. Fields that are deliberately nullable lists (load_avg, gpu_mem_by_gpu) are kept.
func Normalize(v any) { normalize(reflect.ValueOf(v)) }

var keepNil = map[string]bool{"LoadAvg": true, "GPUMemByGPU": true}

func normalize(v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			normalize(v.Elem())
		}
	case reflect.Struct:
		t := v.Type()
		for i := 0; i < v.NumField(); i++ {
			f := v.Field(i)
			if !f.CanSet() {
				continue
			}
			if keepNil[t.Field(i).Name] {
				continue
			}
			switch f.Kind() {
			case reflect.Slice:
				if f.IsNil() {
					f.Set(reflect.MakeSlice(f.Type(), 0, 0))
				}
			case reflect.Map:
				if f.IsNil() {
					f.Set(reflect.MakeMap(f.Type()))
				}
			}
			normalize(f)
		}
	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			normalize(v.Index(i))
		}
	case reflect.Map:
		for _, k := range v.MapKeys() {
			e := v.MapIndex(k)
			if e.Kind() == reflect.Pointer || e.Kind() == reflect.Interface {
				normalize(e)
			}
		}
	}
}
