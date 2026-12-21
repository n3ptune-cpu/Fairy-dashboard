package poller

import (
	"slices"
	"testing"

	"github.com/n3ptune-cpu/Fairy-dashboard/internal/config"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/testutil"
)

func TestConnectionLiveReload(t *testing.T) {
	cfg := testutil.Config(t, []string{"https://one"}, "http://laptop", "http://tower")
	cfg.PanelProxmox = true
	t.Setenv("PVE_SECRET", "valid-long-read-secret")
	original := slices.Clone(cfg.Proxmox)
	if err := config.SaveProxmox(cfg.DataDir, nil, original); err != nil {
		t.Fatal(err)
	}
	p, err := New(cfg, config.Secrets{SessionSecret: "test"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	c := original[0]
	token, power, err := p.ImportCredentials(c)
	if err != nil || token != "valid-long-read-secret" {
		t.Fatal("environment token unavailable", err)
	}
	c.PanelCredential, err = config.StoreClusterSecret(cfg.DataDir, token, power)
	if err != nil {
		t.Fatal(err)
	}
	c.PowerTokenSecretEnv, c.PowerSecret = "", power
	c.TokenSecretEnv, c.TokenSecret, c.ClusterName = "", token, "Updated"
	next := config.ProxmoxList{c}
	if err = p.SaveConnection(c.ID, original, next); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PVE_SECRET", "")
	loaded, err := config.ReadProxmox(cfg.DataDir)
	if err != nil || loaded[0].TokenSecret != token || loaded[0].PowerSecret != token {
		t.Fatal("read token did not survive reload", err)
	}
	if live, ok := p.ClusterCfg(c.ID); !ok || live.ClusterName != "Updated" {
		t.Fatal("live edit missing")
	}
	if err = p.SaveConnection(c.ID, next, config.ProxmoxList{}); err != nil {
		t.Fatal(err)
	}
	if _, ok := p.ClusterCfg(c.ID); ok {
		t.Fatal("removed cluster still active")
	}
	if err = p.SaveConnection(c.ID, config.ProxmoxList{}, next); err != nil {
		t.Fatal(err)
	}
	if _, ok := p.ClusterCfg(c.ID); !ok {
		t.Fatal("new cluster missing")
	}
}
