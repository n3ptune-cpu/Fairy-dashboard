package admin

import (
	"errors"
	"fmt"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/config"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/statefile"
	"gopkg.in/yaml.v3"
	"os"
	"path/filepath"
	"reflect"
)

func (c *cli) importProxmox(args []string) (int, error) {
	if len(args) > 1 || len(args) == 1 && args[0] != "--apply" {
		return 2, errUsage
	}
	data, err := os.ReadFile(c.cfgPath)
	if err != nil {
		return 1, err
	}
	cfg, err := config.ParseFull(data)
	if err != nil {
		return 1, err
	}
	if cfg.PanelProxmox || len(cfg.Proxmox) == 0 {
		return 1, errors.New("no config.yaml Proxmox entries to import")
	}
	var doc yaml.Node
	if err = yaml.Unmarshal(data, &doc); err != nil {
		return 1, err
	}
	root := doc.Content[0]
	found := false
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "proxmox" {
			root.Content[i].Value = "panel_proxmox"
			root.Content[i+1] = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"}
			found = true
		}
	}
	if !found {
		return 1, errors.New("expected a top-level proxmox key")
	}
	trimmed, err := yaml.Marshal(&doc)
	if err != nil {
		return 1, err
	}
	out := filepath.Join(cfg.DataDir, "config.proxmox-migrated.yaml")
	if _, err = os.Lstat(out); !os.IsNotExist(err) {
		return 1, fmt.Errorf("cannot safely create %s", out)
	}
	for _, p := range cfg.Proxmox {
		fmt.Fprintf(c.out, "Import %s (prefix %q, %d endpoints)\n", p.ID, p.Prefix(), len(p.URLs))
	}
	if len(args) == 0 {
		fmt.Fprintln(c.out, "Preview only. Use --apply to write the panel records and candidate config.")
		return 0, nil
	}
	if err = config.SaveProxmox(cfg.DataDir, nil, cfg.Proxmox); err != nil {
		if !errors.Is(err, config.ErrProxmoxChanged) {
			return 1, err
		}
		// A previous attempt may have completed the first write.
	}
	check, err := config.ParseFull(trimmed)
	if err != nil {
		return 1, err
	}
	cfg.PanelProxmox = true
	if !reflect.DeepEqual(cfg, check) {
		return 1, errors.New("candidate differs from original or existing panel records changed; original config untouched")
	}
	if err = statefile.WriteAtomic(out, trimmed, 0600); err != nil {
		return 1, err
	}
	fmt.Fprintf(c.out, "Back up %s, review and install %s in its place, then restart Fairy. Keep fairy.env unchanged.\n", c.cfgPath, out)
	return 0, nil
}
