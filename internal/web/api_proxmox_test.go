package web

import (
	"strings"
	"testing"

	"github.com/n3ptune-cpu/Fairy-dashboard/internal/config"
)

const clusterPath = "/api/admin/proxmox"

func init() {
	matrixRoutes = append(matrixRoutes, writeRoute{pattern: "PUT " + clusterPath, path: clusterPath, body: "PROXMOX", adminOnly: true, stepUp: true})
}

func setupPanelProxmox(t *testing.T, e *env) map[string]any {
	t.Helper()
	e.s.Cfg.PanelProxmox = true
	list := config.ProxmoxList{{ID: "lab", ClusterName: "Before", URLs: []string{"https://one", "https://two"}, TokenID: "admin@pve!api", TokenSecretEnv: "SECRET_PVE"}}
	if err := config.SaveProxmox(e.s.Cfg.DataDir, nil, list); err != nil {
		t.Fatal(err)
	}
	return map[string]any{"id": "lab", "revision": clusterRevision(list[0]), "name": "After", "templates": true, "preferred": 1}
}

func TestPanelProxmoxEdit(t *testing.T) {
	e := setup(t)
	body := setupPanelProxmox(t, e)
	cookie := e.cookie(controller(), 0)
	if r := e.do("GET", clusterPath, nil); r.code != 401 {
		t.Fatal(r.code)
	}
	if r := e.do("GET", clusterPath, nil, "Cookie", cookie); r.code != 200 || strings.Contains(string(r.raw), "SECRET_PVE") || strings.Contains(string(r.raw), "admin@") {
		t.Fatalf("%d %s", r.code, r.raw)
	}
	put := func() resp {
		return e.do("PUT", clusterPath, body, "Cookie", cookie, "X-Requested-With", "fairy", "Content-Type", "application/json")
	}
	if r := put(); r.code != 200 {
		t.Fatalf("%d %s", r.code, r.raw)
	}
	if r := put(); r.code != 409 {
		t.Fatalf("stale edit: %d", r.code)
	}
	list, err := config.ReadProxmox(e.s.Cfg.DataDir)
	if err != nil || list[0].ClusterName != "After" || list[0].URLs[0] != "https://two" || list[0].TokenSecretEnv != "SECRET_PVE" || !list[0].IncludeTemplates {
		t.Fatal(list, err)
	}
}

func TestPanelProxmoxDestinationsAndRemove(t *testing.T) {
	e := setup(t)
	body := setupPanelProxmox(t, e)
	cookie := e.cookie(controller(), 0)
	put := func() resp {
		return e.do("PUT", clusterPath, body, "Cookie", cookie, "X-Requested-With", "fairy", "Content-Type", "application/json")
	}
	body["urls"] = []string{"https://different"}
	body["preferred"] = 0
	if r := put(); r.code != 422 {
		t.Fatalf("redirected existing credential: %d", r.code)
	}
	body["operation"] = "remove"
	if r := put(); r.code != 422 {
		t.Fatalf("missing typed ID: %d", r.code)
	}
	body["confirm"] = "lab"
	if r := put(); r.code != 200 {
		t.Fatalf("remove: %d %s", r.code, r.raw)
	}
	list, err := config.ReadProxmox(e.s.Cfg.DataDir)
	if err != nil || len(list) != 0 {
		t.Fatal("did not persist removal", err)
	}
}
