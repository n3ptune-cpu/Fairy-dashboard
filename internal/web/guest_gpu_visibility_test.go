package web

import (
	"testing"

	"github.com/n3ptune-cpu/Fairy-dashboard/internal/model"
)

func TestGuestGPUReadingsRespectAgentVisibility(t *testing.T) {
	guest := model.System{ID: "guest", Kind: "qemu", GuestGPUAgentID: "guest-agent",
		GPUs: []model.Gpu{{Name: "GPU measured by agent"}}}
	v := &view{vis: map[string]bool{"guest": true}}
	clean, changed := v.clean(guest)
	if !changed || len(clean.GPUs) != 0 || len(guest.GPUs) != 1 {
		t.Fatalf("hidden agent's GPU was exposed or the snapshot was changed: %+v", clean)
	}
	v.vis["guest-agent"] = true
	if allowed, changed := v.clean(guest); changed || len(allowed.GPUs) != 1 {
		t.Fatal("GPU readings were lost when both systems were visible")
	}
	agent := model.System{ID: "guest-agent", ProxmoxGuestID: "guest"}
	delete(v.vis, "guest")
	if hidden, changed := v.clean(agent); !changed || hidden.ProxmoxGuestID != "" {
		t.Fatal("visible agent revealed an otherwise hidden guest")
	}
}
