package managed

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/n3ptune-cpu/Fairy-dashboard/internal/config"
)

// importYAML has the shapes a real config.yaml has: a relay agent, a fan-control agent whose BMC power-on goes
// through the relay, an agent linked to a Proxmox node (its Wake-on-LAN is under the node's id), power links,
// and entries that stay (proxmox:, oidc:).
const importYAML = `
public_url: https://panel.example.com
data_dir: %DIR%
oidc: {issuer: "https://id.example.com", client_id: cid, allowed_groups: [viewers]}
proxmox:
  - {id: c1, cluster_name: C1, site: Home, urls: ["https://pve1:8006"], token_id: "fairy@pve!panel", token_secret_env: IMP_PVE, verify_tls: false}
agents:
  - {id: wake-agent, name: WAKE, url: "http://wake:9101", token_env: IMP_T_WAKE, control_token_env: IMP_C_WAKE, group: Home, site: Home,
     power_control: true, self_update: true, wol_relay: true,
     power_links: {plug-a: cyrene-agent}, power_exclude_from_total: [corner]}
  - {id: cyrene-agent, name: CYRENE, url: "http://cyrene:9101", token_env: IMP_T_CYR, control_token_env: IMP_C_CYR, group: Rack, site: Home,
     power_control: true, fan_control: {vendor: supermicro, control_token_env: IMP_C_CYR}}
  - {id: msi-agent, name: MSI, url: "http://msi:9101", token_env: IMP_T_MSI, control_token_env: IMP_C_MSI, node: MSI, links_to: c1-node-msi, site: Home,
     power_control: true}
  - {id: plain-agent, name: PLAIN, url: "http://plain:9101", token_env: IMP_T_PLAIN, site: Home}
systems:
  - {id: cyrene-agent, bmc_power: {relay: wake-agent, target: cyrene-bmc}}
  - {id: c1-node-msi, wol: {mac: "d4:0d:ab:14:16:36", relay: wake-agent, broadcast: 192.168.3.255}}
  - {id: qemu-100, name: A VM, dwservice_url: "https://www.dwservice.net/en/login.html?loginUser=vm"}
`

func importEnv(t *testing.T) func(string) string {
	t.Helper()
	env := map[string]string{}
	for i, n := range []string{"IMP_T_WAKE", "IMP_C_WAKE", "IMP_T_CYR", "IMP_C_CYR", "IMP_T_MSI", "IMP_C_MSI", "IMP_T_PLAIN"} {
		env[n] = strings.Repeat(string(rune('a'+i)), 32)
	}
	return func(k string) string { return env[k] }
}

func importConfig(t *testing.T, dir string) []byte {
	t.Helper()
	t.Setenv("IMP_PVE", "pve-secret-uuid")
	return []byte(strings.ReplaceAll(importYAML, "%DIR%", dir))
}

func TestImportMovesAgentsAndTheyComeBackTheSame(t *testing.T) {
	dir := t.TempDir()
	data := importConfig(t, dir)
	orig, err := config.ParseFull(data)
	if err != nil {
		t.Fatal(err)
	}
	getenv := importEnv(t)

	var items []Imported
	var agentIDs, systemIDs []string
	used := map[string]bool{}
	for _, a := range orig.Agents {
		var sys *config.SystemOverride
		for i := range orig.Systems {
			id := orig.Systems[i].ID
			if (id == a.ID || (a.LinksTo != "" && id == a.LinksTo)) && !used[id] {
				sys = &orig.Systems[i]
			}
		}
		im, err := FromConfig(a, sys, "linux", getenv, time.Now())
		if err != nil {
			t.Fatalf("%s: %v", a.ID, err)
		}
		if im.SystemID != "" {
			used[im.SystemID] = true
			systemIDs = append(systemIDs, im.SystemID)
		}
		agentIDs = append(agentIDs, a.ID)
		items = append(items, im)
	}

	trimmed, err := TrimConfig(data, agentIDs, systemIDs)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(trimmed), "wake-agent") || strings.Contains(string(trimmed), "d4:0d:ab") {
		t.Fatalf("moved entries are still in the config:\n%s", trimmed)
	}
	if !strings.Contains(string(trimmed), "qemu-100") || !strings.Contains(string(trimmed), "proxmox:") {
		t.Fatalf("entries that stay are gone:\n%s", trimmed)
	}
	base, err := config.ParseFull(trimmed)
	if err != nil {
		t.Fatalf("trimmed config: %v\n%s", err, trimmed)
	}

	// the hosts reference each other (the relay): Order finds an order that works, wherever the relay is listed
	ordered, failed := Order(base, []Imported{items[1], items[2], items[3], items[0]})
	if len(failed) != 0 || len(ordered) != 4 {
		t.Fatalf("ordered %d, failed %v", len(ordered), failed)
	}
	pos := map[string]int{}
	for i, it := range ordered {
		pos[it.Host.ID] = i
	}
	// a host that is not the relay's (plain-agent) may come before it; the two that name the relay may not
	if pos["wake-agent"] > pos["cyrene-agent"] || pos["wake-agent"] > pos["msi-agent"] {
		t.Fatalf("the relay must come before the hosts that use it, got %v", pos)
	}

	// write them, then start the way the panel does: config.yaml without them, then Merge
	s := NewStore(dir + "/data")
	for _, it := range ordered {
		if err := s.Put(it.Host, it.Secret); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := os.ReadFile(s.Path())
	for _, tok := range []string{strings.Repeat("a", 32), strings.Repeat("b", 32)} {
		if strings.Contains(string(b), tok) {
			t.Fatal("a token is in managed-hosts.yaml")
		}
	}
	cfg2, err := config.ParseFull(trimmed)
	if err != nil {
		t.Fatal(err)
	}
	added, skipped, err := s.Merge(cfg2)
	if err != nil || len(skipped) != 0 || len(added) != 4 {
		t.Fatalf("merge: added %d, skipped %v, err %v", len(added), skipped, err)
	}

	// every setting of the old entries is on the merged agents
	got := map[string]config.Agent{}
	for _, a := range cfg2.Agents {
		got[a.ID] = a
	}
	for _, want := range orig.Agents {
		g, ok := got[want.ID]
		if !ok {
			t.Fatalf("%s is gone", want.ID)
		}
		if !g.Managed || g.Token == "" {
			t.Errorf("%s: not managed or no token: %+v", want.ID, g)
		}
		if g.Name != want.Name || g.URL != want.URL || g.Node != want.Node || g.LinksTo != want.LinksTo || g.Site != want.Site ||
			g.PowerControl != want.PowerControl || g.SelfUpdate != want.SelfUpdate || g.WolRelay != want.WolRelay ||
			g.HomeAssistantSystem != want.HomeAssistantSystem {
			t.Errorf("%s:\n got %+v\nwant %+v", want.ID, g, want)
		}
		if !reflect.DeepEqual(g.PowerLinks, want.PowerLinks) || !reflect.DeepEqual(g.PowerExcludeFromTotal, want.PowerExcludeFromTotal) {
			t.Errorf("%s: power links: %v %v", want.ID, g.PowerLinks, g.PowerExcludeFromTotal)
		}
		if (g.FanControl != nil) != (want.FanControl != nil) {
			t.Errorf("%s: fan_control %v, want %v", want.ID, g.FanControl, want.FanControl)
		}
		if want.ControlEnv() != "" && g.ControlToken == "" {
			t.Errorf("%s: lost its control token", want.ID)
		}
	}
	// group: kept when it differs from the site
	if g := got["cyrene-agent"].Group; g == nil || *g != "Rack" {
		t.Errorf("cyrene group: %v", g)
	}
	// Wake-on-LAN (under the node's id) and BMC power-on (under the agent's) came back as systems: entries
	sys := map[string]config.SystemOverride{}
	for _, o := range cfg2.Systems {
		sys[o.ID] = o
	}
	if o := sys["c1-node-msi"]; o.Wol == nil || o.Wol.Relay != "wake-agent" || len(o.Wol.AllMACs()) != 1 {
		t.Errorf("msi wol: %+v", o)
	}
	if o := sys["cyrene-agent"]; o.BMCPower == nil || o.BMCPower.Target != "cyrene-bmc" {
		t.Errorf("cyrene bmc: %+v", o)
	}
	if _, ok := sys["qemu-100"]; !ok {
		t.Error("the systems: entry that stays is gone")
	}
}

func TestImportRefusesWhatItCannotCarry(t *testing.T) {
	good := strings.Repeat("x", 32)
	env := func(k string) string {
		switch k {
		case "T":
			return good
		case "C":
			return good + "c"
		}
		return ""
	}
	tags := []string{"a"}
	cases := map[string]config.Agent{
		"tags":          {ID: "a", URL: "http://a:9101", TokenEnv: "T", Labels: config.Labels{Tags: tags}},
		"missing token": {ID: "a", URL: "http://a:9101", TokenEnv: "NOPE"},
		"same token":    {ID: "a", URL: "http://a:9101", TokenEnv: "T", ControlTokenEnv: "T"},
		"two controls": {ID: "a", URL: "http://a:9101", TokenEnv: "T", ControlTokenEnv: "C",
			FanControl: &config.FanControl{Vendor: "supermicro", ControlTokenEnv: "T"}},
	}
	for name, a := range cases {
		if _, err := FromConfig(a, nil, "linux", env, time.Now()); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := FromConfig(config.Agent{ID: "a", URL: "http://a:9101", TokenEnv: "T"}, nil, "beos", env, time.Now()); err == nil {
		t.Error("an unknown system was accepted")
	}
}

// An agents: entry with node: and no links_to was linked to its node by the id_prefix; once it is a managed host
// it must say so, or the node's page does not find it (no Re-pair).
func TestLinkNodeWritesTheInferredNodeAsLinksTo(t *testing.T) {
	a := config.Agent{ID: "straw-xeon-xd4-agent", Node: "XEON-XD4"}
	im := Imported{Host: Host{ID: a.ID, Node: a.Node}}
	if im.Host.Shown() != a.ID {
		t.Fatalf("before: shown as %q", im.Host.Shown())
	}
	im.LinkNode(a, "straw-node-xeon-xd4")
	if im.Host.LinksTo != "straw-node-xeon-xd4" || im.Host.Shown() != "straw-node-xeon-xd4" {
		t.Fatalf("links_to %q, shown as %q", im.Host.LinksTo, im.Host.Shown())
	}
	if got := im.Host.Agent(Secret{}).LinksTo; got != "straw-node-xeon-xd4" {
		t.Fatalf("the agents: entry it comes back as has links_to %q", got)
	}
	if len(im.Notes) != 1 {
		t.Fatalf("notes: %v", im.Notes)
	}

	for name, c := range map[string]struct {
		agent config.Agent
		node  string
	}{
		"has its own links_to": {config.Agent{ID: "x", Node: "N", LinksTo: "mine"}, "other-node-n"},
		"has no node:":         {config.Agent{ID: "y"}, "other-node-n"},
		"no node is decided":   {config.Agent{ID: "z", Node: "N"}, ""},
	} {
		other := Imported{Host: Host{ID: c.agent.ID, Node: c.agent.Node, LinksTo: c.agent.LinksTo}}
		other.LinkNode(c.agent, c.node)
		if other.Host.LinksTo != c.agent.LinksTo || len(other.Notes) != 0 {
			t.Errorf("%s: links_to %q, notes %v", name, other.Host.LinksTo, other.Notes)
		}
	}
}
