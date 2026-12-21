package web

import (
	"context"
	"testing"
	"time"

	"github.com/n3ptune-cpu/Fairy-dashboard/internal/jsonx"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/testutil"
)

func TestDesktopNotificationConsent(t *testing.T) {
	e := setup(t)
	ck := e.cookie(controller(), time.Hour)
	post := func(text string) resp {
		return e.do("POST", "/api/admin/hosts/laptop/notify", map[string]string{"message": text}, "Cookie", ck, "X-Requested-With", "fairy", "Content-Type", "application/json")
	}
	if r := post("Test"); r.code != 409 {
		t.Fatalf("off %d %s", r.code, r.raw)
	}
	e.b.Mu.Lock()
	e.b.Metrics["laptop"] = func() (jsonx.M, error) {
		m := testutil.AgentMetrics()
		m["features"].(jsonx.M)["desktop_notifications"] = true
		return m, nil
	}
	e.b.Reply = func(id, path string) (int, jsonx.M, error) {
		if id == "laptop" && path == "/desktop/notify" {
			return 202, jsonx.M{"queued": true}, nil
		}
		return 0, nil, nil
	}
	e.b.Mu.Unlock()
	e.s.Poller.PollOnce(context.Background())
	if r := post("first\nsecond"); r.code != 422 {
		t.Fatal(r.code)
	}
	if r := post("Maintenance at 8"); r.code != 202 || r.body["queued"] != true {
		t.Fatalf("expected queued without step-up %d %s", r.code, r.raw)
	}
}
