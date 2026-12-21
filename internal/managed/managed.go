// Package managed is the panel's own list of hosts added with "Add host": managed-hosts.yaml (no secrets) and
// secrets/<id>.json (the agent's tokens, 0600) in the panel's data folder (/var/lib/fairy), which the service
// may write, unlike /etc/fairy/config.yaml. At start they are merged into the config: config.yaml wins when
// both name the same id, and every entry goes through the same validation as a hand-written one.
package managed

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/n3ptune-cpu/Fairy-agent/pkg/configutil"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/config"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/statefile"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/textsafe"
)

// FileName is the list of managed hosts in the data folder.
const FileName = "managed-hosts.yaml"

// Options are what the Add host dialog asked the agent to do (kept for Re-pair's command).
type Options struct {
	PowerControl bool   `yaml:"power_control,omitempty" json:"power_control"`
	SelfUpdate   bool   `yaml:"self_update,omitempty" json:"self_update"`
	WolRelay     bool   `yaml:"wol_relay,omitempty" json:"wol_relay"`
	UPS          bool   `yaml:"ups,omitempty" json:"ups"`
	UPSName      string `yaml:"ups_name,omitempty" json:"ups_name"`
	CoreTemp     bool   `yaml:"coretemp,omitempty" json:"coretemp"`
	IPMI         bool   `yaml:"ipmi,omitempty" json:"ipmi"`
}

// Control reports whether an option needs the control token.
func (o Options) Control() bool { return o.PowerControl || o.SelfUpdate || o.WolRelay }

// Host is one managed host (no secrets).
type Host struct {
	ID      string `yaml:"id" json:"id"`
	Name    string `yaml:"name" json:"name"`
	URL     string `yaml:"url" json:"url"`
	Site    string `yaml:"site,omitempty" json:"site"`
	OS      string `yaml:"os" json:"os"` // linux | windows
	Node    string `yaml:"node,omitempty" json:"node"`
	GuestID string `yaml:"guest_id,omitempty" json:"guest_id,omitempty"` // Proxmox guest this agent runs in
	// SystemID is the id the host shows as: its own id, or the Proxmox node's it is attached to (node:).
	SystemID string      `yaml:"system_id,omitempty" json:"system_id"`
	Options  Options     `yaml:"options" json:"options"`
	Wol      *config.Wol `yaml:"wol,omitempty" json:"wol,omitempty"` // waking this host: its MACs and the relay agent
	// Proxmox: the host is a standalone Proxmox VE node whose read-only API token came with the pairing
	// (Add host "Yes: a new node"); its secret is in the host's secrets file, its CA next to it.
	Proxmox *PVE `yaml:"proxmox,omitempty" json:"proxmox,omitempty"`
	// ProxmoxWanted: Add host asked the node for its token (install.sh --proxmox); kept for Re-pair.
	ProxmoxWanted bool `yaml:"proxmox_wanted,omitempty" json:"proxmox_wanted"`
	// BMCPower: powering it on through its BMC, by a relay agent's bmc_relay target.
	BMCPower *config.BMCPower `yaml:"bmc_power,omitempty" json:"bmc_power,omitempty"`
	// What an agents: entry of config.yaml can say that Add host does not ask for. `fairy admin import-agents`
	// fills these when it moves such an entry into the panel; all of them are optional and each means what the
	// key of the same name means in config.yaml (see config.Agent).
	LinksTo               string              `yaml:"links_to,omitempty" json:"links_to,omitempty"`
	Group                 string              `yaml:"group,omitempty" json:"group,omitempty"` // only when it differs from Site
	DWServiceURL          string              `yaml:"dwservice_url,omitempty" json:"dwservice_url,omitempty"`
	VerifyTLS             *bool               `yaml:"verify_tls,omitempty" json:"verify_tls,omitempty"`
	PowerLinks            map[string]string   `yaml:"power_links,omitempty" json:"power_links,omitempty"`
	PowerExcludeFromTotal []string            `yaml:"power_exclude_from_total,omitempty" json:"power_exclude_from_total,omitempty"`
	UPSPowers             map[string][]string `yaml:"ups_powers,omitempty" json:"ups_powers,omitempty"`
	UPSNames              map[string]string   `yaml:"ups_names,omitempty" json:"ups_names,omitempty"`
	SocketLinks           map[string]string   `yaml:"socket_links,omitempty" json:"socket_links,omitempty"`
	HomeAssistantSystem   string              `yaml:"home_assistant_system,omitempty" json:"home_assistant_system,omitempty"`
	// FanControl is the BMC vendor of config.yaml's fan_control (only "supermicro"). Its control token is the
	// host's control token (Secret.ControlToken): there is no second one.
	FanControl string    `yaml:"fan_control,omitempty" json:"fan_control,omitempty"`
	AddedAt    time.Time `yaml:"added_at" json:"added_at"`
	AddedBy    string    `yaml:"added_by,omitempty" json:"added_by"`
	// What the agent said when it paired.
	AgentVersion string `yaml:"agent_version,omitempty" json:"agent_version"`
	Hostname     string `yaml:"hostname,omitempty" json:"hostname"`
	// ControlPaired: the agent handed over a control token (a control feature is on).
	ControlPaired bool `yaml:"control_paired,omitempty" json:"control_paired"`
	// Pairing is how the host's current tokens were handed over: PairingV2 when the agent's answer was
	// verified with the join code, "" for a host paired by an older panel (the old exchange could not tell
	// the agent from anything else that answered; Re-pair replaces such a pairing with a verified one).
	Pairing string `yaml:"pairing,omitempty" json:"pairing,omitempty"`
}

// PairingV2 marks a host whose pairing answer was verified (pairing v2).
const PairingV2 = "v2"

// Secret is a managed host's tokens.
type Secret struct {
	Token        string `json:"token"`
	ControlToken string `json:"control_token,omitempty"`
	// PVETokenSecret is the Proxmox API token's secret of a node added with Add host.
	PVETokenSecret string `json:"pve_token_secret,omitempty"`
}

// PVE is a managed Proxmox VE node (no secret): the panel's proxmox: entry for it.
type PVE struct {
	ID         string `yaml:"id" json:"id"`                   // the proxmox: entry's id
	IDPrefix   string `yaml:"id_prefix" json:"id_prefix"`     // <site>-<node>-: keeps its system ids unique
	Node       string `yaml:"node" json:"node"`               // the node's name
	URL        string `yaml:"url" json:"url"`                 // https://<Tailscale name>:8006
	ServerName string `yaml:"server_name" json:"server_name"` // the name its certificate is issued for
	TokenID    string `yaml:"token_id" json:"token_id"`       // fairy@pve!panel-<node>
	CA         bool   `yaml:"ca" json:"ca"`                   // the node's own CA is kept (else public CAs)
}

// TokenName is the token's name on the node (for `pveum user token remove fairy@pve <name>`).
func (p PVE) TokenName() string {
	_, n, _ := strings.Cut(p.TokenID, "!")
	return n
}

// Agent is the host as a config.yaml agents: entry.
func (h Host) Agent(sec Secret) config.Agent {
	a := config.Agent{ID: h.ID, Name: h.Name, URL: h.URL, Node: h.Node, Managed: true, Token: sec.Token,
		ControlToken: sec.ControlToken}
	a.Site = h.Site
	if h.Site != "" {
		g := h.Site
		a.Group = &g
	}
	if sec.ControlToken != "" {
		a.PowerControl, a.SelfUpdate, a.WolRelay = h.Options.PowerControl, h.Options.SelfUpdate, h.Options.WolRelay
	}
	if h.Proxmox != nil && h.SystemID != "" { // its own node: linked by id, not by name (names repeat across sites)
		a.Node, a.LinksTo = "", h.SystemID
	}
	if h.lostNode() {
		a.Node = ""
	}
	// the settings an imported config.yaml entry brought along (zero for a host that Add host made)
	if h.Group != "" {
		g := h.Group
		a.Group = &g
	}
	if h.LinksTo != "" && h.Proxmox == nil && !h.lostNode() {
		a.LinksTo = h.LinksTo
	}
	if h.GuestID != "" && h.Proxmox == nil && h.Node == "" && !h.ProxmoxWanted && a.LinksTo == "" {
		a.LinksTo = h.GuestID
	}
	a.DWServiceURL, a.VerifyTLS, a.HomeAssistantSystem = h.DWServiceURL, h.VerifyTLS, h.HomeAssistantSystem
	a.PowerLinks, a.SocketLinks, a.UPSNames = maps.Clone(h.PowerLinks), maps.Clone(h.SocketLinks), maps.Clone(h.UPSNames)
	a.UPSPowers = maps.Clone(h.UPSPowers)
	a.PowerExcludeFromTotal = slices.Clone(h.PowerExcludeFromTotal)
	if h.FanControl != "" && sec.ControlToken != "" {
		a.FanControl = &config.FanControl{Vendor: h.FanControl}
	}
	return a
}

// lostNode reports a host that was added as "a new Proxmox node" and has no node entry of its own (any more):
// a Re-pair was answered without a Proxmox token. Its node name is the machine's own word from its first
// pairing (Add host never lets an admin choose a node for such a host), so it is never used to link the host
// to a node by name: the node of that name may belong to another cluster (T-48). An older release left
// the name and the old node id in managed-hosts.yaml for such a host; this is how they are read.
func (h Host) lostNode() bool { return h.ProxmoxWanted && h.Proxmox == nil }

// Shown is the id the host shows as in the panel.
func (h Host) Shown() string {
	if h.LinksTo != "" && h.Proxmox == nil && !h.lostNode() {
		return h.LinksTo
	}
	if h.SystemID != "" && !h.lostNode() {
		return h.SystemID
	}
	return h.ID
}

// Override is the host's systems: entry (Wake-on-LAN, BMC power-on), nil without either.
func (h Host) Override() *config.SystemOverride {
	o := &config.SystemOverride{ID: h.Shown(), ManagedBy: h.ID}
	if h.Wol != nil && len(h.Wol.AllMACs()) > 0 {
		w := *h.Wol
		o.Wol = &w
	}
	if h.BMCPower != nil {
		b := *h.BMCPower
		o.BMCPower = &b
	}
	if o.Wol == nil && o.BMCPower == nil {
		return nil
	}
	return o
}

// Entry builds the configuration entries for a host and its tokens.
func (h Host) Entry(sec Secret) Entry {
	return Entry{Host: h, Agent: h.Agent(sec), Override: h.Override()}
}

// ProxmoxEntry is the node's proxmox: entry (nil unless the host is a managed Proxmox node).
func (h Host) ProxmoxEntry(sec Secret, caFile string) *config.Proxmox {
	p := h.Proxmox
	if p == nil {
		return nil
	}
	prefix := p.IDPrefix
	c := &config.Proxmox{ID: p.ID, ClusterName: p.Node, IDPrefix: &prefix, Standalone: true, Site: h.Site,
		URLs: []string{p.URL}, TokenID: p.TokenID, TLSServerName: p.ServerName, Managed: true, TokenSecret: sec.PVETokenSecret}
	if h.Site != "" {
		g := h.Site
		c.Group = &g
	}
	if p.CA {
		c.CAFile = caFile
	}
	return c
}

var idRe = regexp.MustCompile(`[^a-z0-9]+`)

// IDFor makes a system id from a host name ("SRV-WINPC" -> "srv-winpc").
func IDFor(name string) string {
	id := strings.Trim(idRe.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if len(id) > 60 {
		id = strings.Trim(id[:60], "-")
	}
	for _, p := range []string{"node-", "qemu-", "lxc-"} { // reserved for Proxmox ids
		if strings.HasPrefix(id, p) {
			id = "host-" + id
		}
	}
	if !configutil.ValidID(id) {
		return ""
	}
	return id
}

// Store reads and writes the managed hosts. Safe for concurrent use; the file is replaced in one step.
type Store struct {
	dir string
	mu  sync.Mutex
}

// NewStore uses dataDir (/var/lib/fairy).
func NewStore(dataDir string) *Store { return &Store{dir: dataDir} }

// Path is managed-hosts.yaml.
func (s *Store) Path() string { return filepath.Join(s.dir, FileName) }

func (s *Store) secretPath(id string) string {
	return filepath.Join(s.dir, "secrets", "agent-"+id+".json")
}

// CAPath is where a managed Proxmox node's CA certificate is kept.
func (s *Store) CAPath(id string) string {
	return filepath.Join(s.dir, "secrets", "pve-"+id+"-ca.pem")
}

// EntryOf is h.Entry plus its proxmox: entry (with the CA file of this store).
func (s *Store) EntryOf(h Host, sec Secret) Entry {
	e := h.Entry(sec)
	e.Proxmox = h.ProxmoxEntry(sec, s.CAPath(h.ID))
	return e
}

// PutCA keeps a managed Proxmox node's CA certificate (0600).
func (s *Store) PutCA(id string, pemData []byte) error {
	if !configutil.ValidID(id) {
		return fmt.Errorf("invalid host id %q", id)
	}
	return writeAtomic(s.CAPath(id), pemData)
}

type fileData struct {
	Hosts []Host `yaml:"hosts"`
}

const header = "# Hosts added in the Fairy panel (Add host). Written by the panel: change them there (Re-pair, Remove).\n" +
	"# Their tokens are in secrets/ next to this file. A host with the same id in /etc/fairy/config.yaml wins.\n"

// Load returns the managed hosts (none when the file does not exist).
func (s *Store) Load() ([]Host, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load()
}

func (s *Store) load() ([]Host, error) {
	b, err := statefile.ReadFile(s.Path(), statefile.MaxBytes) // a plain file of a sane size, or it is not read
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var d fileData
	if err := yaml.Unmarshal(b, &d); err != nil {
		return nil, fmt.Errorf("%s: %w", s.Path(), err)
	}
	for i := range d.Hosts { // the two texts a machine supplied (a file of an earlier release kept them as sent)
		h := &d.Hosts[i]
		h.AgentVersion, h.Hostname = textsafe.Cut(h.AgentVersion, 64), textsafe.Cut(h.Hostname, 64)
	}
	return d.Hosts, nil
}

// writeAtomic replaces one of the store's files (0600): statefile.WriteAtomic, the panel's one way to do that.
func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return statefile.WriteAtomic(path, data, 0o600)
}

func (s *Store) save(hosts []Host) error {
	b, err := yaml.Marshal(fileData{Hosts: hosts})
	if err != nil {
		return err
	}
	return writeAtomic(s.Path(), append([]byte(header), b...))
}

// Put adds or replaces a host and its tokens (the tokens first, so a host is never listed without them).
func (s *Store) Put(h Host, sec Secret) error {
	if !configutil.ValidID(h.ID) {
		return fmt.Errorf("invalid host id %q", h.ID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	hosts, err := s.load()
	if err != nil {
		return err
	}
	b, _ := json.Marshal(sec)
	if err := writeAtomic(s.secretPath(h.ID), b); err != nil {
		return err
	}
	hosts = slices.DeleteFunc(hosts, func(x Host) bool { return x.ID == h.ID })
	return s.save(append(hosts, h))
}

// Remove forgets a host and its tokens.
func (s *Store) Remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	hosts, err := s.load()
	if err != nil {
		return err
	}
	n := len(hosts)
	hosts = slices.DeleteFunc(hosts, func(x Host) bool { return x.ID == id })
	if len(hosts) == n {
		return os.ErrNotExist
	}
	if err := s.save(hosts); err != nil {
		return err
	}
	if err := os.Remove(s.secretPath(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Remove(s.CAPath(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Secret reads a host's tokens.
func (s *Store) Secret(id string) (Secret, error) {
	var sec Secret
	if !configutil.ValidID(id) {
		return sec, fmt.Errorf("invalid host id %q", id)
	}
	b, err := statefile.ReadFile(s.secretPath(id), statefile.MaxBytes) // a plain file of a sane size, like every state file
	if err != nil {
		return sec, err
	}
	if err := json.Unmarshal(b, &sec); err != nil {
		return sec, fmt.Errorf("%s: %w", s.secretPath(id), err)
	}
	if len(sec.Token) < 24 || (sec.ControlToken != "" && (len(sec.ControlToken) < 24 || sec.ControlToken == sec.Token)) {
		return sec, fmt.Errorf("%s: %w", s.secretPath(id), errTokensUnusable)
	}
	return sec, nil
}

// errTokensUnusable: a tokens file that is JSON and does not hold tokens the panel can use.
var errTokensUnusable = errors.New("tokens too short or equal")

// TokensProblem says what is wrong with a host's tokens file, for the page ("": nothing): in fixed words, with
// the file's name and without its folder, and never with anything that is in the file. The error of Secret
// has both (the full path, and from a file that is not JSON the character the decoder stopped at): that is
// for the log and for `fairy admin config check`, which the admin reads on the panel host itself; a page in a
// browser is told no more than which file to look at and what kind of thing is wrong with it.
func (s *Store) TokensProblem(id string) string {
	_, err := s.Secret(id)
	if err == nil {
		return ""
	}
	if !configutil.ValidID(id) {
		return "its id is not one a host can have"
	}
	file := "its tokens file " + filepath.Base(s.secretPath(id))
	var syntax *json.SyntaxError
	var kind *json.UnmarshalTypeError
	switch {
	case errors.Is(err, os.ErrNotExist):
		return file + " is missing"
	case statefile.IsNotAFile(err):
		return file + " is not a plain file"
	case errors.Is(err, errTokensUnusable):
		return file + " does not hold usable tokens"
	case errors.As(err, &syntax), errors.As(err, &kind), errors.Is(err, io.ErrUnexpectedEOF):
		return file + " is not valid JSON"
	}
	return file + " cannot be read"
}

// ListNote is the one line about a list that holds no host although it looks as if it should (emptyList), for
// the page: the same words, with the names of the files and without the folder they are in. "" for a list
// that holds a host, and for one that cannot be read (the page says that by itself).
func (s *Store) ListNote() string {
	if hosts, err := s.Load(); err != nil || len(hosts) > 0 {
		return ""
	}
	return strings.ReplaceAll(s.emptyList(), folderPrefix(s.dir), "")
}

// folderPrefix is what the path of every file of a store in dir starts with, as filepath.Join writes it: dir
// in its shortest form, and one separator. data_dir is taken as config.yaml has it, and "/var/lib/fairy/"
// (a slash at its end) is as good a way to write the folder as "/var/lib/fairy": the paths are the same, so
// what is taken out of a line for the page must be the same too. With dir and a separator put together as
// they were written, "/var/lib/fairy//" was looked for, was in no path, and the page's line kept the folder.
func folderPrefix(dir string) string {
	dir = filepath.Clean(dir)
	if strings.HasSuffix(dir, string(filepath.Separator)) { // a root: its separator is the one
		return dir
	}
	return dir + string(filepath.Separator)
}

// Entry is a host ready to be added to the configuration: the agent, (with Wake-on-LAN / BMC power-on) its
// systems: entry and (a Proxmox node) its proxmox: entry.
type Entry struct {
	Host     Host
	Agent    config.Agent
	Override *config.SystemOverride
	Proxmox  *config.Proxmox
}

// Check validates one host against cfg exactly like a hand-written agents: (and systems:) entry, on a copy of
// cfg: the id must be new, the URL, site, node, Wake-on-LAN MACs and relay valid.
func Check(cfg *config.Panel, e Entry) error {
	for _, a := range cfg.Agents {
		if a.ID == e.Agent.ID {
			return fmt.Errorf("an agent with id %s is already configured", a.ID)
		}
	}
	c := *cfg
	c.Agents = append(slices.Clone(cfg.Agents), e.Agent)
	c.Systems = slices.Clone(cfg.Systems)
	if e.Override != nil {
		c.Systems = withOverride(c.Systems, *e.Override)
		if c.Systems == nil {
			return fmt.Errorf("systems: in config.yaml already has an entry for %s", e.Override.ID)
		}
	}
	c.Proxmox = slices.Clone(cfg.Proxmox)
	if e.Proxmox != nil {
		for _, x := range cfg.Proxmox {
			if x.ID == e.Proxmox.ID {
				return fmt.Errorf("a proxmox entry with id %s is already configured", x.ID)
			}
			if x.Prefix() == e.Proxmox.Prefix() {
				return fmt.Errorf("the proxmox entry %s already uses the id prefix %q", x.ID, x.Prefix())
			}
		}
		c.Proxmox = append(c.Proxmox, *e.Proxmox)
	}
	return c.Validate()
}

// withOverride returns systems with the entry "Add host" makes for a host (its Wake-on-LAN, its BMC power-on)
// in it; nil when config.yaml has an entry with that id that the two cannot be put together with.
//
// They can when the hand-written entry holds nothing but the machine's own timings for "Update unpowered
// hosts" ({id: x, wake_update: {...}}: config.SystemOverride.OnlyWakeUpdate): "Add host" has no place to set
// those, and without this a host with Wake-on-LAN, the kind of host the timings are for, could not have them
// (the host was skipped at the start: "systems: in config.yaml already has an entry"). The generated entry
// then takes the block and stands in the hand-written entry's place. Anything else in the hand-written entry
// (a name, a wol:, a site) is refused as before: of two entries only one could count.
func withOverride(systems []config.SystemOverride, o config.SystemOverride) []config.SystemOverride {
	out := slices.Clone(systems)
	for i, x := range out {
		if x.ID != o.ID {
			continue
		}
		if !x.OnlyWakeUpdate() {
			return nil
		}
		o.WakeUpdate = x.WakeUpdate
		out[i] = o
		return out
	}
	return append(out, o)
}

// Merge loads the managed hosts and adds the valid ones to cfg (config.yaml wins on id conflicts). It returns
// the entries added and one line per host that was skipped (for the log and `fairy admin config check`).
//
// An error is a list that cannot be read at all: managed-hosts.yaml is unreadable, not YAML, or not a plain
// file (a symbolic link, a pipe, a folder: the panel reads its state files only as plain files), or a host's
// tokens file is not a plain file. The caller must not go on without the hosts: the panel's start refuses
// (audit 5, r3-p4-03: with managed-hosts.yaml as a link the panel started with every added host gone and one
// line in the log, and an update went through like that). A host whose tokens file is missing or does not
// hold tokens is skipped as before ("Re-pair it"): that is one host, and it says so on the Add host dialog.
func (s *Store) Merge(cfg *config.Panel) ([]Entry, []string, error) {
	hosts, err := s.Load()
	if err != nil {
		return nil, nil, err
	}
	var added []Entry
	var skipped []string
	if len(hosts) == 0 {
		if line := s.emptyList(); line != "" {
			skipped = append(skipped, line)
		}
	}
	// why host i is skipped ("": it is not), so that the lines come out in the file's order
	why := make([]string, len(hosts))
	entries := make([]Entry, len(hosts))
	var waiting []int
	for i, h := range hosts {
		sec, err := s.Secret(h.ID)
		if statefile.IsNotAFile(err) {
			return nil, nil, fmt.Errorf("the tokens of the host %s: %w", h.ID, err)
		}
		if err != nil {
			why[i] = fmt.Sprintf("managed host %s: tokens unreadable (%v): Re-pair it", h.ID, err)
			continue
		}
		entries[i] = s.EntryOf(h, sec)
		waiting = append(waiting, i)
	}
	// A host is checked against the agents added before it, and one can name another host as its relay
	// (wol.relay, bmc_power.relay). Re-pair puts a host at the end of the list, so a relay can come after the
	// host that uses it, and that host must not be skipped for it. So the hosts that did not pass are tried
	// again for as long as one more gets in. The first pass is the old loop; a list in which every relay comes
	// first is added in the same order as before. What never passes (a clash with config.yaml, a bad entry) is
	// skipped with the reason of its last try.
	for progress := true; progress && len(waiting) > 0; {
		progress = false
		var still []int
		for _, i := range waiting {
			e := entries[i]
			if err := Check(cfg, e); err != nil {
				why[i] = fmt.Sprintf("managed host %s skipped: %v", hosts[i].ID, oneLine(err))
				still = append(still, i)
				continue
			}
			why[i] = ""
			cfg.Agents = append(cfg.Agents, e.Agent)
			if e.Override != nil {
				cfg.Systems = withOverride(cfg.Systems, *e.Override) // not nil: Check passed
				j := slices.IndexFunc(cfg.Systems, func(x config.SystemOverride) bool { return x.ID == e.Override.ID })
				o := cfg.Systems[j] // with the machine's own timings from config.yaml, if it has them
				e.Override = &o
			}
			if e.Proxmox != nil {
				cfg.Proxmox = append(cfg.Proxmox, *e.Proxmox)
			}
			added = append(added, e)
			progress = true
		}
		waiting = still
	}
	for _, line := range why {
		if line != "" {
			skipped = append(skipped, line)
		}
	}
	return added, skipped, nil
}

// emptyList is the one line for a list that holds no host although it looks as if it should (""): the tokens
// of added hosts are still in secrets/, or the file is there without the two comment lines the panel always
// writes (0 bytes, blanks, "null": a file that was emptied, not one the panel wrote). Such a list decodes as
// "no hosts", so the panel started without every machine that was added in it, and without a word (audit 6,
// r4-p2-06). The start goes on (an empty list is a valid list); the line is logged at the start, shown on the
// Add host dialog and listed by `fairy admin config check`, like a host that was skipped.
func (s *Store) emptyList() string {
	var ids []string
	if names, err := filepath.Glob(filepath.Join(s.dir, "secrets", "agent-*.json")); err == nil {
		for _, n := range names {
			ids = append(ids, strings.TrimSuffix(strings.TrimPrefix(filepath.Base(n), "agent-"), ".json"))
		}
	}
	b, err := statefile.ReadFile(s.Path(), statefile.MaxBytes)
	missing := errors.Is(err, os.ErrNotExist)
	written := err == nil && strings.HasPrefix(string(b), header) // the panel's own file with no host left in it
	what := FileName + " lists no host"
	switch {
	case missing:
		what = FileName + " is missing"
	case !written:
		what = FileName + " is empty (it does not even hold the two comment lines the panel writes)"
	}
	switch {
	case len(ids) > 0:
		slices.Sort(ids)
		n := len(ids)
		if n > 8 {
			ids = append(ids[:8], "...")
		}
		return fmt.Sprintf("%s, but the tokens of %d host(s) added in the panel are still in %s (%s): the list was emptied, cut off or lost, and these hosts are NOT loaded. "+
			"Put %s back from a backup, or add them again (Add host). If they were removed on purpose, delete their agent-<id>.json files there",
			what, n, filepath.Join(s.dir, "secrets"), strings.Join(ids, ", "), s.Path())
	case !missing && !written:
		return fmt.Sprintf("%s: no host added in the panel is loaded. If hosts were added (Add host), put %s back from a backup", what, s.Path())
	}
	return ""
}

func oneLine(err error) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(err.Error(), "config invalid:", "")), " ")
}
