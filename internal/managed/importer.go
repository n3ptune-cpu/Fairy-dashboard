package managed

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/n3ptune-cpu/Fairy-dashboard/internal/config"
)

// ImportedBy is what AddedBy says for a host that was moved into the panel from config.yaml.
const ImportedBy = "import from config.yaml"

// Imported is one agents: entry of config.yaml as a managed host, with the tokens it took from the environment.
type Imported struct {
	Host   Host
	Secret Secret
	// SystemID is the id of the systems: entry that went into the host (its Wake-on-LAN, its BMC power-on);
	// "" when there was none, or when it has to stay in config.yaml.
	SystemID string
	// Notes are things the person should know about this host (never a token).
	Notes []string
}

// FromConfig turns an agents: entry of config.yaml (and the systems: entry of the row it is shown as, or nil)
// into a managed host. The tokens are read with getenv from the variables the entry names, and are only ever
// copied into the host's Secret: a variable's name may be in an error, its value never.
//
// osName is "linux" or "windows" (config.yaml does not say; Re-pair needs it to make the right command).
// An entry that uses something a managed host cannot hold yet is refused, so that nothing is lost quietly.
func FromConfig(a config.Agent, sys *config.SystemOverride, osName string, getenv func(string) string, now time.Time) (Imported, error) {
	var im Imported
	if a.Managed {
		return im, fmt.Errorf("agent %s is a managed host already", a.ID)
	}
	if osName != "linux" && osName != "windows" {
		return im, fmt.Errorf("agent %s: the system must be linux or windows, not %q", a.ID, osName)
	}
	if len(a.Tags) > 0 || a.Owner != nil {
		return im, fmt.Errorf("agent %s has tags: or owner:, which a managed host cannot hold yet", a.ID)
	}
	tok := getenv(a.TokenEnv)
	if len(tok) < 24 {
		return im, fmt.Errorf("agent %s: %s is not set, or shorter than 24 characters", a.ID, a.TokenEnv)
	}
	var ct string
	if env := a.ControlEnv(); env != "" {
		if a.FanControl != nil && a.ControlTokenEnv != "" && a.FanControl.ControlTokenEnv != a.ControlTokenEnv {
			return im, fmt.Errorf("agent %s: control_token_env (%s) and fan_control.control_token_env (%s) are two different tokens; "+
				"a managed host has one control token. Make them the same variable first", a.ID, a.ControlTokenEnv, a.FanControl.ControlTokenEnv)
		}
		if ct = getenv(env); len(ct) < 24 {
			return im, fmt.Errorf("agent %s: %s is not set, or shorter than 24 characters", a.ID, env)
		}
		if ct == tok {
			return im, fmt.Errorf("agent %s: the control token must differ from the read token", a.ID)
		}
	}
	h := Host{
		ID: a.ID, Name: a.DisplayName(), URL: a.URL, Site: a.Site, OS: osName, Node: a.Node,
		LinksTo: a.LinksTo, DWServiceURL: a.DWServiceURL, VerifyTLS: a.VerifyTLS,
		HomeAssistantSystem:   a.HomeAssistantSystem,
		PowerLinks:            maps.Clone(a.PowerLinks),
		PowerExcludeFromTotal: slices.Clone(a.PowerExcludeFromTotal),
		UPSPowers:             maps.Clone(a.UPSPowers),
		UPSNames:              maps.Clone(a.UPSNames),
		SocketLinks:           maps.Clone(a.SocketLinks),
		Options:               Options{PowerControl: a.PowerControl, SelfUpdate: a.SelfUpdate, WolRelay: a.WolRelay},
		AddedAt:               now.UTC(), AddedBy: ImportedBy,
		ControlPaired: ct != "",
	}
	if a.Group != nil && *a.Group != a.Site {
		h.Group = *a.Group
	}
	if a.FanControl != nil {
		h.FanControl = a.FanControl.Vendor
	}
	im.Secret = Secret{Token: tok, ControlToken: ct}
	if sys != nil {
		if movable(*sys) {
			if sys.Wol != nil {
				w := *sys.Wol
				h.Wol = &w
				if w.PasswordEnv != "" {
					im.Notes = append(im.Notes, "Wake-on-LAN password: still read from the variable "+w.PasswordEnv+", keep it in the environment file")
				}
			}
			if sys.BMCPower != nil {
				b := *sys.BMCPower
				h.BMCPower = &b
			}
			im.SystemID = sys.ID
		} else {
			im.Notes = append(im.Notes, "its systems: entry "+sys.ID+" has a name, labels, dwservice_url or wake_update, "+
				"which a managed host cannot hold yet: that entry stays in config.yaml (and so does its Wake-on-LAN)")
		}
	}
	im.Host = h
	return im, nil
}

// LinkNode writes down the node page an agents: entry was linked to without saying so. An entry with node: and
// no links_to relied on the panel inferring its Proxmox node from the id_prefix its id begins with (config
// check lists these as "inferred from id_prefix"). A managed host is matched to its page by the id it shows
// as (Host.Shown): without links_to that is its own id, not its node's, so the node's page never found the host
// and showed no Re-pair. nodeID is the node id the configuration decides for the agent ("" when it decides none);
// an entry that has its own links_to, or no node:, is left as it is. It changes nothing at runtime: the panel
// was already making the same link.
func (im *Imported) LinkNode(a config.Agent, nodeID string) {
	if nodeID == "" || a.Node == "" || a.LinksTo != "" || im.Host.LinksTo != "" {
		return
	}
	im.Host.LinksTo = nodeID
	im.Notes = append(im.Notes, "no links_to: its node page "+nodeID+" was worked out from the id_prefix; it is written as links_to now, "+
		"so that the page finds the host (Re-pair)")
}

// movable reports whether a systems: entry holds nothing but what a managed host can carry (Wake-on-LAN, BMC
// power-on).
func movable(o config.SystemOverride) bool {
	return o.Name == "" && o.DWServiceURL == "" && o.WakeUpdate == nil && o.Site == "" && o.Group == nil && o.Owner == nil && len(o.Tags) == 0
}

// Order puts the hosts in an order in which every one passes Check against base and the hosts before it: a
// relay or a linked agent comes before the hosts that name it. managed-hosts.yaml is read in that order at
// every start, so the order written is the one that works. base is the configuration WITHOUT the entries that
// are moved. Hosts that cannot be placed are returned with the last reason Check gave.
func Order(base *config.Panel, items []Imported) (ordered []Imported, failed map[string]error) {
	c := *base
	c.Agents = slices.Clone(base.Agents)
	c.Systems = slices.Clone(base.Systems)
	c.Proxmox = slices.Clone(base.Proxmox)
	rest := slices.Clone(items)
	for len(rest) > 0 {
		var next []Imported
		reasons := map[string]error{}
		for _, it := range rest {
			e := it.Host.Entry(it.Secret)
			if err := Check(&c, e); err != nil {
				next = append(next, it)
				reasons[it.Host.ID] = err
				continue
			}
			c.Agents = append(c.Agents, e.Agent)
			if e.Override != nil {
				c.Systems = withOverride(c.Systems, *e.Override)
			}
			ordered = append(ordered, it)
		}
		if len(next) == len(rest) {
			return ordered, reasons
		}
		rest = next
	}
	return ordered, nil
}

// TrimConfig returns config.yaml's text without the agents: entries and systems: entries with these ids; a list
// that is empty afterwards goes too. Everything else is kept (yaml.v3 keeps the comments of what stays, but
// the file is written out again, so spacing may differ).
func TrimConfig(data []byte, agentIDs, systemIDs []string) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("config.yaml is not a mapping")
	}
	top := doc.Content[0]
	var content []*yaml.Node
	for k := 0; k+1 < len(top.Content); k += 2 {
		key, val := top.Content[k], top.Content[k+1]
		var drop []string
		switch key.Value {
		case "agents":
			drop = agentIDs
		case "systems":
			drop = systemIDs
		}
		if drop != nil && val.Kind == yaml.SequenceNode {
			before := len(val.Content)
			var kept []*yaml.Node
			for _, item := range val.Content {
				if item.Kind == yaml.MappingNode && slices.Contains(drop, scalarOf(item, "id")) {
					continue
				}
				kept = append(kept, item)
			}
			val.Content = kept
			if len(kept) == 0 && before > 0 {
				continue // the list is empty now: the key goes with it
			}
		}
		content = append(content, key, val)
	}
	top.Content = content
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// scalarOf is the value of a key of a mapping node ("" when it is not there or not a scalar).
func scalarOf(m *yaml.Node, key string) string {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key && m.Content[i+1].Kind == yaml.ScalarNode {
			return strings.TrimSpace(m.Content[i+1].Value)
		}
	}
	return ""
}
