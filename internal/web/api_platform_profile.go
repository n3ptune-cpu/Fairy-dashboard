package web

import (
	"encoding/json"

	"github.com/n3ptune-cpu/Fairy-agent/pkg/agent/api"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/apierr"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/config"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/jsonx"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/model"
)

func (c *reqCtx) platformProfileAgent() (config.Agent, model.System, error) {
	id := c.r.PathValue("id")
	x, err := c.find(id)
	if err != nil {
		return config.Agent{}, x, err
	}
	a, ok := c.s.Poller.AgentFor(id)
	if !ok || !x.PlatformProfile || !a.HasControl() {
		return config.Agent{}, x, apierr.New(404, "Thermal profiles are not configured on this system")
	}
	return a, x, nil
}

func (s *Server) getPlatformProfile(c *reqCtx) error {
	if _, err := c.requireUser(); err != nil {
		return err
	}
	a, _, err := c.platformProfileAgent()
	if err != nil {
		return err
	}
	release, err := c.agentRead(a.ID)
	if err != nil {
		return err
	}
	defer release()
	data, err := c.agentCall(a, "GET", "/platform-profile", nil)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(data)
	var state struct {
		Choices  []string `json:"choices"`
		Active   string   `json:"active"`
		Firmware string   `json:"firmware"`
	}
	if err != nil || json.Unmarshal(encoded, &state) != nil || len(state.Choices) > 3 {
		return apierr.New(502, "Invalid thermal profile status")
	}
	for _, mode := range state.Choices {
		if !api.ValidPlatformProfile(mode) {
			return apierr.New(502, "Invalid thermal profile option")
		}
	}
	if !api.ValidPlatformProfile(state.Active) {
		state.Active = ""
	}
	switch state.Firmware {
	case "low-power", "balanced", "performance", "quiet", "cool", "balanced-performance", "custom":
	default:
		state.Firmware = ""
	}
	c.json(200, state)
	return nil
}

func (s *Server) setPlatformProfile(c *reqCtx) error {
	u, err := c.controlAllowed(true)
	if err != nil {
		return err
	}
	if !s.control.allow(u.Sub) {
		return c.limited(u, s.control, "too many control requests")
	}
	a, x, err := c.platformProfileAgent()
	if err != nil {
		return err
	}
	var body struct {
		Mode string `json:"mode"`
	}
	if err := c.decodeBody(&body); err != nil {
		return err
	}
	if !api.ValidPlatformProfile(body.Mode) {
		return apierr.New(422, "Choose a valid thermal profile")
	}
	params := map[string]any{"profile": body.Mode}
	fail := func(err error) error {
		c.audit(u, "thermal.profile", x.ID, params, errorOutcome(err))
		return err
	}
	req := api.ApprovalRequest{Verb: api.ApprovePlatformProfile, Mode: &body.Mode}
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
	data, err := c.agentCall(a, "POST", "/platform-profile/set", map[string]any{"mode": body.Mode, "approval": ap})
	if err != nil {
		return fail(err)
	}
	if jsonx.S(data, "active") != body.Mode {
		return fail(apierr.New(502, "The agent did not confirm the requested thermal profile"))
	}
	c.audit(u, "thermal.profile", x.ID, params, "ok")
	c.json(200, map[string]string{"message": x.Name + " is using the " + body.Mode + " power profile"})
	return nil
}
