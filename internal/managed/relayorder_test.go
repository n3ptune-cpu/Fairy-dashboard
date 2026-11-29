package managed

import (
	"strings"
	"testing"

	"github.com/n3ptune-cpu/Fairy-dashboard/internal/config"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/testutil"
)

// A host that uses another host as its relay must be added whichever of the two comes first in
// managed-hosts.yaml: Re-pair puts the re-paired host at the end of the list, which used to make the hosts
// that use it as their relay (Wake-on-LAN, BMC power-on) vanish at the next start.
func TestMergeRelayAfterItsUser(t *testing.T) {
	cfg := testutil.Config(t, []string{"https://pve.example:8006"}, "http://127.0.0.1:1", "http://127.0.0.1:2")
	s := NewStore(cfg.DataDir)
	// the users come first, their relays last (the order Re-pair leaves)
	if err := s.Put(Host{ID: "sleepy", Name: "sleepy", URL: "http://sleepy:9101", OS: "windows",
		Wol: &config.Wol{MAC: "aa:bb:cc:dd:ee:10", Relay: "relay-box"}}, Secret{Token: tokA}); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(Host{ID: "relay-box", Name: "relay-box", URL: "http://relay-box:9101", OS: "linux",
		Options: Options{WolRelay: true}}, Secret{Token: tokA + "r", ControlToken: tokB + "r"}); err != nil {
		t.Fatal(err)
	}
	// a host that never passes is still skipped, with its reason, and does not stop the others
	if err := s.Put(Host{ID: "bad", Name: "bad", URL: "http://bad:9101", OS: "linux",
		Wol: &config.Wol{MAC: "aa:bb:cc:dd:ee:11", Relay: "nobody"}}, Secret{Token: tokA}); err != nil {
		t.Fatal(err)
	}
	n := len(cfg.Agents)
	added, skipped, err := s.Merge(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 2 || len(cfg.Agents) != n+2 {
		t.Fatalf("added %d (agents %d, was %d), skipped %v", len(added), len(cfg.Agents), n, skipped)
	}
	got := []string{added[0].Agent.ID, added[1].Agent.ID}
	if got[0] != "relay-box" || got[1] != "sleepy" {
		t.Fatalf("added in the order %v", got)
	}
	if len(skipped) != 1 || !strings.Contains(skipped[0], "bad") || !strings.Contains(skipped[0], "wol_relay") {
		t.Fatalf("skipped: %v", skipped)
	}
}
