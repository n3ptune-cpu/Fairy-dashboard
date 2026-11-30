package admin

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/n3ptune-cpu/Fairy-dashboard/internal/config"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/managed"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/poller"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/statefile"
)

// importAgents is `fairy admin import-agents`: it moves the agents: entries of config.yaml (and the systems:
// entries of their Wake-on-LAN and BMC power-on) into the panel's own list (managed-hosts.yaml, tokens in
// secrets/), the way Add host keeps a host, so that they can be changed in the panel and config.yaml no longer
// has to be edited for them. Without --apply it changes nothing and says what it would do.
//
// The service user cannot write /etc/fairy, so the command never touches config.yaml: it writes the file
// WITHOUT the moved entries next to the panel's data and prints how to put it in place.
func (c *cli) importAgents(args []string) (int, error) {
	fs := flag.NewFlagSet("import-agents", flag.ContinueOnError)
	fs.SetOutput(c.errw)
	apply := fs.Bool("apply", false, "write the hosts and the trimmed config (without it: only say what would be done)")
	windows := fs.String("windows", "", "ids of the agents that run Windows, comma separated (every other one is taken as Linux)")
	only := fs.String("only", "", "ids of the agents to move, comma separated (default: every agent of config.yaml)")
	out := fs.String("out", "", "where the config without the moved entries is written (default: <data_dir>/config.migrated.yaml)")
	if err := fs.Parse(args); err != nil {
		return 2, errUsage
	}
	if fs.NArg() != 0 {
		return 2, errUsage
	}
	if err := c.load(); err != nil {
		return 1, err
	}
	data, err := os.ReadFile(c.cfgPath)
	if err != nil {
		return 1, err
	}
	winIDs, onlyIDs := splitIDs(*windows), splitIDs(*only)
	// the node page each agent is linked to by the configuration (links_to, or worked out from id_prefix)
	nodeOf := map[string]string{}
	decided, _ := poller.NodeAgents(c.cfg)
	for node, agent := range decided {
		nodeOf[agent] = node
	}

	// 1. what moves
	var items []managed.Imported
	var problems []string
	var agentIDs, systemIDs []string
	usedSystems := map[string]bool{}
	for _, a := range c.cfg.Agents {
		if len(onlyIDs) > 0 && !slices.Contains(onlyIDs, a.ID) {
			continue
		}
		sys := c.systemFor(a, usedSystems)
		osName := "linux"
		if slices.Contains(winIDs, a.ID) {
			osName = "windows"
		}
		im, err := managed.FromConfig(a, sys, osName, os.Getenv, time.Now())
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		im.LinkNode(a, nodeOf[a.ID])
		if im.SystemID != "" {
			usedSystems[im.SystemID] = true
			systemIDs = append(systemIDs, im.SystemID)
		}
		agentIDs = append(agentIDs, a.ID)
		items = append(items, im)
	}
	for _, id := range onlyIDs {
		if !slices.ContainsFunc(c.cfg.Agents, func(a config.Agent) bool { return a.ID == id }) {
			problems = append(problems, fmt.Sprintf("--only %s: config.yaml has no agent with that id", id))
		}
	}
	if len(problems) > 0 {
		return c.importFailed("Nothing is imported until these are fixed:", problems)
	}
	if len(items) == 0 {
		fmt.Fprintln(c.out, "config.yaml has no agents: entry to move.")
		return 0, nil
	}

	// 2. config.yaml without them must still be a valid config, and every host must pass the check that the
	// panel makes at every start, in an order in which it passes
	trimmed, err := managed.TrimConfig(data, agentIDs, systemIDs)
	if err != nil {
		return 1, fmt.Errorf("cannot cut the entries out of %s: %w", c.cfgPath, err)
	}
	base, err := config.ParseFull(trimmed)
	if err != nil {
		return c.importFailed("config.yaml without the moved entries would not be valid (something that stays in it names a moved agent):",
			[]string{err.Error()})
	}
	ordered, failed := managed.Order(base, items)
	if len(failed) > 0 {
		var lines []string
		for _, it := range items {
			if err := failed[it.Host.ID]; err != nil {
				lines = append(lines, fmt.Sprintf("%s: %v", it.Host.ID, err))
			}
		}
		return c.importFailed("These hosts would not pass the panel's check, so nothing is imported:", lines)
	}
	store := managed.NewStore(c.cfg.DataDir)
	have, err := store.Load()
	if err != nil {
		return 1, err
	}
	for _, it := range ordered {
		if slices.ContainsFunc(have, func(h managed.Host) bool { return h.ID == it.Host.ID }) {
			problems = append(problems, fmt.Sprintf("%s: the panel's list already has a host with this id (a half-finished import? Remove it in the panel first)", it.Host.ID))
		}
	}
	if len(problems) > 0 {
		return c.importFailed("Nothing is imported:", problems)
	}

	// 3. say it
	outPath := *out
	if outPath == "" {
		outPath = filepath.Join(c.cfg.DataDir, "config.migrated.yaml")
	}
	verb := "Would import"
	if *apply {
		verb = "Importing"
	}
	fmt.Fprintf(c.out, "%s %d host(s), in this order:\n", verb, len(ordered))
	for _, it := range ordered {
		h := it.Host
		extra := ""
		if it.Secret.ControlToken != "" {
			extra = ", control token"
		}
		fmt.Fprintf(c.out, "  %-24s %s  (%s, read token%s)\n", cell(h.ID), cell(h.Name), h.OS, extra)
		if it.SystemID != "" {
			fmt.Fprintf(c.out, "      moves its systems: entry %s (Wake-on-LAN / BMC power-on)\n", cell(it.SystemID))
		}
		for _, n := range it.Notes {
			fmt.Fprintf(c.out, "      note: %s\n", cell(n))
		}
	}
	var linux []string
	for _, it := range ordered {
		if it.Host.OS == "linux" {
			linux = append(linux, it.Host.ID)
		}
	}
	fmt.Fprintf(c.out, "Taken as Linux (Re-pair makes its command from this; say --windows ID,ID for the others): %s\n", strings.Join(linux, ", "))
	if !*apply {
		fmt.Fprintln(c.out, "\nDry run: nothing was written. Run it again with --apply.")
		return 0, nil
	}

	// 4. do it: hosts first (a failure takes back the ones already written), then the trimmed config
	var done []string
	for _, it := range ordered {
		if err := store.Put(it.Host, it.Secret); err != nil {
			for _, id := range done {
				_ = store.Remove(id)
			}
			return 1, fmt.Errorf("%s: %w (the hosts written before it were taken back; config.yaml is unchanged)", it.Host.ID, err)
		}
		done = append(done, it.Host.ID)
	}
	if err := statefile.WriteAtomic(outPath, trimmed, 0o600); err != nil {
		for _, id := range done {
			_ = store.Remove(id)
		}
		return 1, fmt.Errorf("cannot write %s: %w (the hosts were taken back; nothing changed)", outPath, err)
	}
	c.log("host.import", strings.Join(done, ","), map[string]any{"count": len(done), "from": c.cfgPath})
	fmt.Fprintf(c.out, "\nDone: %d host(s) are in %s, their tokens in %s.\n", len(done),
		store.Path(), filepath.Join(c.cfg.DataDir, "secrets"))
	fmt.Fprintf(c.out, "config.yaml itself was NOT changed. The copy without the moved entries is %s.\n", outPath)
	fmt.Fprintln(c.out, "Next, as root (a host that stays in config.yaml wins over its copy here, so the old entries must go):")
	fmt.Fprintf(c.out, "  cp %s %s.before-import\n", c.cfgPath, c.cfgPath)
	fmt.Fprintf(c.out, "  cat %s > %s     # keeps the file's owner and mode\n", outPath, c.cfgPath)
	fmt.Fprintln(c.out, "  systemctl restart fairy")
	fmt.Fprintln(c.out, "Check that every host is online, then `fairy admin config check`. The AGENT_TOKEN_* lines of the environment")
	fmt.Fprintln(c.out, "file are not used for these hosts any more; leave them until you have seen that, then delete them.")
	return 0, nil
}

// systemFor is the systems: entry that belongs to an agent's row: the one with the id the row is shown as
// (links_to), or the agent's own id. Each entry is handed to one agent only.
func (c *cli) systemFor(a config.Agent, used map[string]bool) *config.SystemOverride {
	ids := []string{a.ID}
	if a.LinksTo != "" {
		ids = []string{a.LinksTo, a.ID}
	}
	for _, id := range ids {
		for i := range c.cfg.Systems {
			if c.cfg.Systems[i].ID == id && !used[id] {
				return &c.cfg.Systems[i]
			}
		}
	}
	return nil
}

func (c *cli) importFailed(head string, lines []string) (int, error) {
	fmt.Fprintln(c.out, head)
	for _, l := range lines {
		fmt.Fprintf(c.out, "  - %s\n", cell(l))
	}
	return 1, errors.New("import refused; nothing was written")
}

func splitIDs(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
