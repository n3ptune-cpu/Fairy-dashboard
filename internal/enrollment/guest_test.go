package enrollment

import (
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/managed"
	"testing"
)

func TestEnrollAgentInProxmoxGuest(t *testing.T) {
	m := &Manager{Hooks: Hooks{GuestExists: func(id string) bool { return id == "lab-qemu-100" }}}
	req := Request{Name: "guest-100", OS: "windows", GuestID: "lab-qemu-100"}
	h, err := m.hostEntry(req, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if h.GuestID != req.GuestID || h.Agent(managed.Secret{}).LinksTo != req.GuestID || h.Shown() != h.ID {
		t.Fatalf("guest enrollment lost its link or its own row: %+v", h)
	}
	req.Node = "pve"
	if _, err := m.hostEntry(req, nil, nil); err == nil {
		t.Fatal("accepted both a node and guest")
	}
	req.Node, req.GuestID = "", "unknown"
	if _, err := m.hostEntry(req, nil, nil); err == nil {
		t.Fatal("accepted unknown guest")
	}
}
