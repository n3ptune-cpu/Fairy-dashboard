package web

import (
	"encoding/json"

	"github.com/n3ptune-cpu/Fairy-agent/pkg/agent/api"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/apierr"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/config"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/model"
)

func (c *reqCtx) fanFloorAgent() (config.Agent, *model.System, error) {
	id := c.r.PathValue("id")
	x, err := c.find(id)
	if err != nil {
		return config.Agent{}, nil, err
	}
	a, ok := c.s.Poller.AgentFor(id)
	if !ok || x.Kind != "agent" || !x.FanFloor || !a.HasControl() {
		return config.Agent{}, nil, apierr.New(404, "Fan minimums are not configured on this system")
	}
	return a, &x, nil
}

func (s *Server) getFanFloor(c *reqCtx) error {
	if _, err := c.requireUser(); err != nil {
		return err
	}
	a, _, err := c.fanFloorAgent()
	if err != nil {
		return err
	}
	release, err := c.agentRead(a.ID)
	if err != nil {
		return err
	}
	defer release()
	data, err := c.agentCall(a, "GET", "/fan/minimum", nil)
	if err != nil {
		return err
	}
	type row struct {
		Channel string `json:"channel"`
		Percent int    `json:"percent"`
		Expires int64  `json:"expires,omitempty"`
	}
	encoded, err := json.Marshal(data["channels"])
	var rows []row
	if err != nil || json.Unmarshal(encoded, &rows) != nil || len(rows) > 3 {
		return apierr.New(502, "Invalid fan minimum status")
	}
	out := []row{}
	for _, r := range rows {
		if api.ValidFanFloorChannel(r.Channel) && r.Percent >= 0 && r.Percent <= 100 {
			out = append(out, r)
		}
	}
	c.json(200, map[string]any{"channels": out})
	return nil
}

func (s *Server) setFanFloor(c *reqCtx) error {
	u, err := c.controlAllowed(true)
	if err != nil {
		return err
	}
	if !s.control.allow(u.Sub) {
		return c.limited(u, s.control, "too many control requests")
	}
	a, x, err := c.fanFloorAgent()
	if err != nil {
		return err
	}
	var body struct {
		Channel string `json:"channel"`
		Percent *int   `json:"percent"`
	}
	if err := c.decodeBody(&body); err != nil {
		return err
	}
	req := api.ApprovalRequest{Verb: api.ApproveFanFloor, Source: &body.Channel, Percent: body.Percent}
	if _, err := req.Canonical(); err != nil {
		return apierr.New(422, err.Error())
	}
	params := map[string]any{"channel": body.Channel, "percent": *body.Percent}
	fail := func(err error) error {
		c.audit(u, "fan.minimum", x.ID, params, errorOutcome(err))
		return err
	}
	ap, err := c.confirmOne(u, "control actions", &approvalTarget{agent: a, name: x.Name, req: req})
	if err != nil {
		if isStepUp(err) {
			return err
		}
		return fail(err)
	}
	if ap == nil {
		return fail(apierr.New(409, "Passkey approval is required"))
	}
	data, err := c.agentCall(a, "POST", "/fan/minimum/set", map[string]any{
		"channel": body.Channel, "percent": *body.Percent, "approval": ap,
	})
	if err != nil {
		return fail(err)
	}
	if data["queued"] != true {
		return fail(apierr.New(502, "The agent did not confirm the requested minimum"))
	}
	c.audit(u, "fan.minimum", x.ID, params, "queued")
	c.json(202, map[string]string{"message": "Fan minimum sent to " + x.Name})
	return nil
}
