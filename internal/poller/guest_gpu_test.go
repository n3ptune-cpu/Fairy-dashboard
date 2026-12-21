package poller

import (
	"context"
	"fmt"
	"testing"

	"github.com/n3ptune-cpu/Fairy-dashboard/internal/jsonx"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/testutil"
)

func TestGPUsFollowProxmoxAgentLinks(t *testing.T) {
	p, b := linkPanel(t, [][2]string{{"lab", "lab-"}},
		fmt.Sprintf(linkAgent, "pve-agent", "Node", "pve-agent", "links_to: lab-node-srv-pvea")+
			fmt.Sprintf(linkAgent, "vm-agent", "VM", "vm-agent", "links_to: lab-qemu-100")+
			fmt.Sprintf(linkAgent, "ct-agent", "CT", "ct-agent", "links_to: lab-lxc-101"),
		"", map[string]string{"lab": "SRV-PVEA"})
	b.PVEOf = func(string) ([]jsonx.M, error) {
		rows := testutil.PVEResources()
		rows[3]["status"] = "running"
		return rows, nil
	}
	for id, name := range map[string]string{"pve-agent": "Host GPU", "vm-agent": "VM GPU", "ct-agent": "CT GPU"} {
		b.Metrics[id] = func() (jsonx.M, error) {
			m := testutil.AgentMetrics()
			m["gpus"] = []any{jsonx.M{"name": name, "vendor": "nvidia", "util_percent": 7.0}}
			return m, nil
		}
	}
	p.PollOnce(context.Background())
	rows := RowsOf(p.Snapshot())
	for _, want := range []struct{ id, kind, gpu string }{
		{"lab-node-srv-pvea", "node", "Host GPU"},
		{"lab-qemu-100", "qemu", "VM GPU"},
		{"lab-lxc-101", "lxc", "CT GPU"},
	} {
		s := rows(want.id)
		if s == nil || s.Kind != want.kind || len(s.GPUs) != 1 || s.GPUs[0].Name != want.gpu {
			t.Errorf("%s: wrong GPU or system type: %+v", want.id, s)
		}
	}
	if vm := rows("vm-agent"); vm == nil || vm.ProxmoxGuestID != "lab-qemu-100" {
		t.Errorf("VM agent lost its own row or its link: %+v", vm)
	}
	if other := rows("lab-qemu-120"); other == nil || len(other.GPUs) != 0 {
		t.Errorf("Unlinked VM inherited a GPU: %+v", other)
	}
	b.PVEOf = func(string) ([]jsonx.M, error) {
		rows := testutil.PVEResources()
		rows[2]["node"] = "SRV-PVEB"
		return rows, nil
	}
	p.PollOnce(context.Background())
	vm := RowsOf(p.Snapshot())("lab-qemu-100")
	if vm == nil || vm.ParentID == nil || *vm.ParentID != "lab-node-srv-pveb" || len(vm.GPUs) != 1 {
		t.Errorf("VM's GPU or dependency did not follow migration: %+v", vm)
	}
}
