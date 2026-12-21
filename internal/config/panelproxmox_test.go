package config

import (
	"errors"
	"fmt"
	"testing"
)

func TestPanelProxmoxStore(t *testing.T) {
	dir := t.TempDir()
	input := []byte(base + fmt.Sprintf("data_dir: '%s'\npanel_proxmox: true\n", dir))
	if _, err := Parse(input); err == nil {
		t.Fatal("missing store was silently ignored")
	}
	list := ProxmoxList{{ID: "lab", URLs: []string{"https://one"}, TokenID: "admin@pve!api"}}
	if err := SaveProxmox(dir, nil, list); err != nil {
		t.Fatal(err)
	}
	if err := SaveProxmox(dir, nil, list); !errors.Is(err, ErrProxmoxChanged) {
		t.Fatal("replaced existing store", err)
	}
	if _, err := Parse(append(input, []byte("proxmox: {urls: [https://two], token_id: 'a@pve!api'}\n")...)); err == nil {
		t.Fatal("accepted both sources")
	}
	cfg, err := Parse(input)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Proxmox[0].ClusterName = "Edited"
	if err := SaveProxmox(dir, list, cfg.Proxmox); err != nil {
		t.Fatal(err)
	}
	if err := SaveProxmox(dir, list, list); !errors.Is(err, ErrProxmoxChanged) {
		t.Fatal("stale edit", err)
	}
	if reloaded, err := Parse(input); err != nil || reloaded.Proxmox[0].ClusterName != "Edited" {
		t.Fatal("restart lost edit", err)
	}
}
