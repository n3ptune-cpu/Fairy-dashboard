package web

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/apierr"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/config"
	"net/url"
	"slices"
	"strings"
	"unicode"
)

func init() {
	actionText["PUT /api/admin/proxmox"] = "edit a Proxmox connection"
	apiDoc = append(apiDoc, struct{ method, path, summary string }{"GET", "/api/admin/proxmox", "Imported Proxmox settings (admin session)"}, struct{ method, path, summary string }{"PUT", "/api/admin/proxmox", "Edit a migrated connection, admin session and confirmation required. Restart to apply."})
}

type clusterEdit struct {
	ID        string  `json:"id"`
	Revision  string  `json:"revision"`
	Name      string  `json:"name"`
	Group     *string `json:"group"`
	Owner     *string `json:"owner"`
	Templates *bool   `json:"templates"`
	Preferred int     `json:"preferred"`
}

func clusterRevision(p config.Proxmox) string {
	b, _ := json.Marshal(p)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

func (s *Server) proxmoxGet(c *reqCtx) error {
	u, err := c.requireSession()
	if err != nil {
		return err
	}
	if _, g, _ := c.grant(); !g.Admin() {
		return c.deny(u, 403, "Proxmox settings require an admin", "not an admin")
	}
	rows := []any{}
	if s.Cfg.PanelProxmox {
		list, err := config.ReadProxmox(s.Cfg.DataDir)
		if err != nil {
			return apierr.New(500, "Cannot read Proxmox settings")
		}
		for _, p := range list {
			hosts := []string{}
			for _, raw := range p.URLs {
				host := "Endpoint"
				if parsed, e := url.Parse(raw); e == nil && parsed.Host != "" {
					host = parsed.Host
				}
				hosts = append(hosts, host)
			}
			rows = append(rows, map[string]any{"id": p.ID, "revision": clusterRevision(p), "name": p.ClusterName, "group": p.Group, "owner": p.Owner, "templates": p.IncludeTemplates, "hosts": hosts})
		}
	}
	c.json(200, map[string]any{"clusters": rows})
	return nil
}

func (s *Server) proxmoxPut(c *reqCtx) error {
	u, err := c.adminSession("Proxmox settings require an admin")
	if err != nil {
		return err
	}
	if !s.Cfg.PanelProxmox {
		return apierr.New(409, "Import Proxmox first")
	}
	var req clusterEdit
	if err = c.decodeBody(&req); err != nil {
		return err
	}
	if req.Templates == nil || strings.TrimSpace(req.Name) == "" {
		return apierr.New(422, "Name and template setting are required")
	}
	for _, v := range []*string{&req.Name, req.Group, req.Owner} {
		if v != nil && (len(*v) > 256 || strings.IndexFunc(*v, unicode.IsControl) >= 0) {
			return apierr.New(422, "Use up to 256 bytes without control characters")
		}
	}
	old, err := config.ReadProxmox(s.Cfg.DataDir)
	if err != nil {
		return apierr.New(500, "Cannot read Proxmox settings")
	}
	i := slices.IndexFunc(old, func(p config.Proxmox) bool { return req.ID == p.ID })
	if i < 0 || clusterRevision(old[i]) != req.Revision {
		return apierr.New(409, "Settings changed. Reopen Proxmox.")
	}
	next := slices.Clone(old)
	p := &next[i]
	if req.Preferred < 0 || req.Preferred >= len(p.URLs) {
		return apierr.New(422, "Choose an existing endpoint")
	}
	// Keep secrets bound to the endpoints approved during import.
	p.URLs = slices.Clone(p.URLs)
	preferred := p.URLs[req.Preferred]
	copy(p.URLs[1:], p.URLs[:req.Preferred])
	p.URLs[0] = preferred
	p.ClusterName, p.Group, p.Owner, p.IncludeTemplates = strings.TrimSpace(req.Name), req.Group, req.Owner, *req.Templates
	if err = c.stepUp(u, "edit Proxmox settings"); err != nil {
		return err
	}
	if !s.adminRL.allow(u.Sub) {
		return c.limited(u, s.adminRL, "too many changes")
	}
	if err = config.SaveProxmox(s.Cfg.DataDir, old, next); err != nil {
		c.audit(u, "proxmox.edit", req.ID, nil, "failed")
		if errors.Is(err, config.ErrProxmoxChanged) {
			return apierr.New(409, "Settings changed. Reopen Proxmox.")
		}
		return apierr.New(500, "Cannot save Proxmox settings")
	}
	c.audit(u, "proxmox.edit", req.ID, map[string]any{"preferred": req.Preferred, "templates": *req.Templates}, "ok")
	c.json(200, map[string]any{"ok": true, "message": "Saved. Restart Fairy to apply Proxmox changes."})
	return nil
}
