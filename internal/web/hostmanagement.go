package web

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/n3ptune-cpu/Fairy-agent/pkg/agent/api"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/apierr"
)

func (s *Server) hostManagement(c *reqCtx) error {
	u, err := c.requireSession()
	if err != nil {
		return err
	}
	if _, g, _ := c.grant(); !g.Admin() {
		return c.deny(u, 403, "Host management requires an admin", "not an admin")
	}
	rows := []any{}
	for _, a := range s.Poller.Agents() {
		id, name := a.ID, a.DisplayName()
		if x := s.Poller.ShownSystem(a.ID); x != nil {
			id, name = x.ID, x.Name
		}
		info, _ := s.Poller.AgentInfo(a.ID)
		rows = append(rows, map[string]any{"id": a.ID, "system": id, "name": name, "node": a.Node, "version": info.Version, "managed": a.Managed, "online": info.Online, "lock": info.Online && info.DesktopLock && a.HasControl(), "notify": info.Online && info.DesktopNotifications && a.HasControl()})
	}
	c.json(200, map[string]any{"agents": rows})
	return nil
}

func (s *Server) lockDesktop(c *reqCtx) error {
	u, err := c.controlAllowed(true)
	if err != nil {
		return err
	}
	if !s.control.allow(u.Sub) {
		return c.limited(u, s.control, "too many control requests")
	}
	var body struct{}
	if err := c.decodeBody(&body); err != nil {
		return err
	}
	id := c.r.PathValue("id")
	fail := func(err error) error {
		c.audit(u, "desktop.lock", id, nil, errorOutcome(err))
		return err
	}
	a, ok := s.Poller.AgentByID(id)
	if !ok {
		return fail(apierr.New(404, "Unknown agent"))
	}
	info, _ := s.Poller.AgentInfo(id)
	if !a.HasControl() || !info.Online || !info.DesktopLock {
		return fail(apierr.New(409, "The agent must be online with remote lock enabled in its tray"))
	}
	name := a.DisplayName()
	if x := s.Poller.ShownSystem(id); x != nil {
		name = x.Name
	}
	ap, err := c.confirmOne(u, "control actions", &approvalTarget{
		agent: a, name: name, req: api.ApprovalRequest{Verb: api.ApproveDesktopLock},
	})
	if err != nil {
		if isStepUp(err) {
			return err
		}
		return fail(err)
	}
	if ap == nil {
		return fail(apierr.New(409, "Passkey approval is required to lock the desktop"))
	}
	status, data, err := s.Poller.AgentRequest(c.r.Context(), a, "POST", "/desktop/lock", map[string]any{"approval": ap})
	if err != nil || status != 202 || data["queued"] != true {
		return fail(apierr.New(502, "The agent did not confirm queuing the lock request"))
	}
	c.audit(u, "desktop.lock", id, nil, "queued")
	c.json(202, map[string]any{"message": "Lock request queued for " + name})
	return nil
}

func (s *Server) sendDesktopNotice(c *reqCtx) error {
	u, err := c.controlAllowed(true)
	if err != nil {
		return err
	}
	if !s.control.allow(u.Sub) {
		return c.limited(u, s.control, "too many control requests")
	}
	id := c.r.PathValue("id")
	var b struct {
		Message string `json:"message"`
	}
	if err = c.decodeBody(&b); err != nil {
		return err
	}
	if strings.TrimSpace(b.Message) == "" || utf8.RuneCountInString(b.Message) > 240 || strings.IndexFunc(b.Message, func(c rune) bool { return unicode.IsControl(c) || unicode.Is(unicode.Cf, c) }) >= 0 {
		return apierr.New(422, "Use 1–240 printable characters on one line")
	}
	outcome := "refused"
	defer func() { c.audit(u, "desktop.notify", id, nil, outcome) }()
	a, ok := s.Poller.AgentByID(id)
	if !ok {
		return apierr.New(404, "Unknown agent")
	}
	info, _ := s.Poller.AgentInfo(id)
	if !a.HasControl() || !info.Online || !info.DesktopNotifications {
		return apierr.New(409, "The agent must be online with a control token and notifications enabled in its tray")
	}
	status, data, err := s.Poller.AgentRequest(c.r.Context(), a, "POST", "/desktop/notify", b)
	if err != nil || status != 202 || data["queued"] != true {
		outcome = "unconfirmed"
		return apierr.New(502, "The agent did not confirm queuing. Check the tray and its inbox.")
	}
	outcome = "queued"
	c.json(202, map[string]any{"queued": true})
	return nil
}
