package config

import (
	"os"
	"strings"
	"testing"
)

func TestPanelCredential(t *testing.T) {
	dir := t.TempDir()
	const secret = "read-token-private-123"
	ref, err := StoreClusterSecret(dir, secret, "")
	if err != nil {
		t.Fatal(err)
	}
	list := ProxmoxList{{ID: "lab", URLs: []string{"https://one"}, TokenID: "admin@pve!api", PanelCredential: ref, TokenSecret: secret}}
	if err = SaveProxmox(dir, nil, list); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(proxmoxPath(dir))
	if err != nil || strings.Contains(string(b), secret) {
		t.Fatal("secret in settings", err)
	}
	loaded, err := ReadProxmox(dir)
	if err != nil || loaded[0].TokenSecret != secret {
		t.Fatal("reload", err)
	}
	if err = SaveProxmox(dir, loaded, ProxmoxList{}); err != nil {
		t.Fatal(err)
	}
	if err = DropClusterSecret(dir, ref); err != nil {
		t.Fatal(err)
	}
	if result, err := ReadProxmox(dir); err != nil || len(result) != 0 {
		t.Fatal("cannot reload empty list", err)
	}
}
