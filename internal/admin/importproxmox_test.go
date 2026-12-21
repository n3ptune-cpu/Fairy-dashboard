package admin

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/n3ptune-cpu/Fairy-dashboard/internal/config"
)

func TestPanelProxmoxImport(t *testing.T) {
	for _, form := range []string{"{urls: [https://one], token_id: 'a@pve!read'}", "[{id: lab, urls: [https://one, https://two], token_id: 'a@pve!read', token_secret_env: READ, power_token_id: 'a@pve!power', power_token_secret_env: WRITE, node_power: true}]"} {
		dir := t.TempDir()
		original := fmt.Sprintf("public_url: https://panel.example.com\noidc: {issuer: https://id.example.com, client_id: fairy}\ndata_dir: '%s'\nproxmox: %s\n", dir, form)
		path := filepath.Join(dir, "config.yaml")
		if err := os.WriteFile(path, []byte(original), 0600); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		c := cli{cfgPath: path, out: &out}
		if _, err := c.importProxmox(nil); err != nil {
			t.Fatal(err)
		}
		if files, _ := os.ReadDir(dir); len(files) != 1 {
			t.Fatal("preview wrote files")
		}
		if _, err := c.importProxmox([]string{"--apply"}); err != nil {
			t.Fatal(err)
		}
		cfg, err := config.LoadFull(filepath.Join(dir, "config.proxmox-migrated.yaml"))
		if err != nil || !cfg.PanelProxmox || len(cfg.Proxmox) != 1 {
			t.Fatal(err)
		}
		if form[0] == '{' && cfg.Proxmox[0].Prefix() != "" {
			t.Fatal("legacy prefix changed")
		}
		if form[0] == '[' && !cfg.Proxmox[0].NodePower {
			t.Fatal("power settings lost")
		}
		if b, _ := os.ReadFile(path); string(b) != original {
			t.Fatal("original changed")
		}
		if _, err := c.importProxmox([]string{"--apply"}); err == nil {
			t.Fatal("overwrote candidate")
		}
	}
}
