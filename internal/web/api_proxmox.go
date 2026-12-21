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
	apiDoc = append(apiDoc, struct{ method, path, summary string }{"GET", "/api/admin/proxmox", "List panel Proxmox connections and credential sources (admin session)"}, struct{ method, path, summary string }{"PUT", "/api/admin/proxmox", "Add, edit, test, migrate the read token or remove a Proxmox connection. Admin session and confirmation required."})
}

type clusterEdit struct {
	Operation  string   `json:"operation"`
	URLs       []string `json:"urls"`
	TokenID    string   `json:"token_id"`
	Secret     string   `json:"secret"`
	Standalone bool     `json:"standalone"`
	Confirm    string   `json:"confirm"`
	ID         string   `json:"id"`
	Revision   string   `json:"revision"`
	Name       string   `json:"name"`
	Group      *string  `json:"group"`
	Owner      *string  `json:"owner"`
	Templates  *bool    `json:"templates"`
	Preferred  int      `json:"preferred"`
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
			endpoints := []string{}
			for _, raw := range p.URLs {
				host := "Endpoint"
				if parsed, e := url.Parse(raw); e == nil && parsed.Host != "" {
					host = parsed.Host
					if parsed.User == nil && parsed.RawQuery == "" && parsed.Fragment == "" && (parsed.Path == "" || parsed.Path == "/") {
						endpoints = append(endpoints, raw)
					}
				}
				hosts = append(hosts, host)
			}
			rows = append(rows, map[string]any{"id": p.ID, "revision": clusterRevision(p), "name": p.ClusterName, "group": p.Group, "owner": p.Owner, "templates": p.IncludeTemplates, "hosts": hosts, "urls": endpoints, "prefix": p.Prefix(), "standalone": p.Standalone, "token_source": credentialSource(p), "power": p.PowerTokenID != ""})
		}
	}
	c.json(200, map[string]any{"clusters": rows, "enabled": s.Cfg.PanelProxmox})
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

	s.proxmoxEditMu.Lock()
	defer s.proxmoxEditMu.Unlock()
	old, err := config.ReadProxmox(s.Cfg.DataDir)
	if err != nil {
		return apierr.New(500, "Cannot read Proxmox settings")
	}
	i := slices.IndexFunc(old, func(p config.Proxmox) bool { return req.ID == p.ID })
	create := req.Operation == "add"
	if create && (i >= 0 || req.ID == "" || len(req.ID) > 64) {
		return apierr.New(422, "Enter a new connection ID")
	}
	if !create && (i < 0 || clusterRevision(old[i]) != req.Revision) {
		return apierr.New(409, "Settings changed. Refresh Host management.")
	}
	next := append(config.ProxmoxList{}, old...)
	if create {
		next = append(next, config.Proxmox{ID: req.ID, Standalone: req.Standalone})
		i = len(next) - 1
	}
	p := &next[i]
	previous := p.PanelCredential
	switch req.Operation {
	case "remove":
		if req.Confirm != req.ID {
			return apierr.New(422, "Enter the connection ID to remove it")
		}
		next = slices.Delete(next, i, i+1)
	case "migrate":
		if previous != "" {
			return apierr.New(409, "Already managed by the panel")
		}
	case "test":
	case "", "edit", "add":
		if req.Templates == nil || strings.TrimSpace(req.Name) == "" {
			return apierr.New(422, "Name and template setting are required")
		}
		for _, v := range []*string{&req.Name, req.Group, req.Owner} {
			if v != nil && (len(*v) > 256 || strings.IndexFunc(*v, unicode.IsControl) >= 0) {
				return apierr.New(422, "Use up to 256 bytes without control characters")
			}
		}
		if req.URLs != nil && !slices.Equal(req.URLs, p.URLs) {
			if len(req.URLs) == 0 || len(req.URLs) > 32 {
				return apierr.New(422, "Use 1-32 endpoints")
			}
			for _, raw := range req.URLs {
				v, e := url.Parse(raw)
				if e != nil || v.Scheme != "https" || v.Hostname() == "" || v.User != nil || v.RawQuery != "" || v.ForceQuery || v.Fragment != "" || (v.Path != "" && v.Path != "/") || len(raw) > 512 {
					return apierr.New(422, "Enter HTTPS origins only, without credentials or paths")
				}
				if !slices.Contains(p.URLs, raw) {
					if p.PowerTokenID != "" {
						return apierr.New(422, "Changing a destination with a separate power token needs a new connection")
					}
					if req.Secret == "" {
						return apierr.New(422, "New destinations require a new read token")
					}
				}
			}
			p.URLs = req.URLs
		}
		if req.Preferred < 0 || req.Preferred >= len(p.URLs) {
			return apierr.New(422, "Choose an endpoint")
		}
		p.URLs = slices.Clone(p.URLs)
		preferred := p.URLs[req.Preferred]
		copy(p.URLs[1:], p.URLs[:req.Preferred])
		p.URLs[0] = preferred
		p.ClusterName, p.Group, p.Owner, p.IncludeTemplates = strings.TrimSpace(req.Name), req.Group, req.Owner, *req.Templates
		if create || req.Secret != "" || req.TokenID != "" {
			if !config.ValidClusterSecret(req.Secret) || req.TokenID == "" {
				return apierr.New(422, "Enter both a token ID and its secret")
			}
			if p.PowerTokenSecretEnv != "" {
				return apierr.New(422, "Move the existing tokens to panel storage before rotating this credential")
			}
			p.TokenID = req.TokenID
			p.TokenSecretEnv = ""
			p.PanelCredential = "pending"
			p.TokenSecret = req.Secret
			p.VerifyTLS = nil
		}
		if err = config.CheckClusterList(next); err != nil {
			return apierr.New(422, "Check the ID, prefix, endpoint list and token ID (user@realm!name)")
		}
	default:
		return apierr.New(422, "Unknown Proxmox operation")
	}
	if err = c.stepUp(u, "manage Proxmox connections"); err != nil {
		return err
	}
	if !s.adminRL.allow(u.Sub) {
		return c.limited(u, s.adminRL, "too many changes")
	}
	outcome := "failed"
	defer func() { c.audit(u, "proxmox.edit", req.ID, map[string]any{"operation": req.Operation}, outcome) }()
	if req.Operation != "test" && s.WakeRuns != nil {
		s.wuStartMu.Lock()
		defer s.wuStartMu.Unlock()
		if run, _ := s.WakeRuns.Snapshot(); run != nil {
			return apierr.New(409, "Wait for the active host update to finish")
		}
	}
	if req.Operation == "migrate" {
		secret, power, e := s.Poller.ImportCredentials(*p)
		if e != nil {
			return apierr.New(422, "No usable read credential found")
		}
		p.PowerTokenSecretEnv, p.PowerSecret = "", power
		p.TokenSecret = secret
		p.TokenSecretEnv = ""
		p.PanelCredential = "pending"
	}
	if req.Operation != "remove" && (req.Operation == "test" || p.PanelCredential == "pending" || (!create && req.URLs != nil && !slices.Equal(p.URLs, old[i].URLs))) {
		if err = s.Poller.TestConnection(c.r.Context(), *p); err != nil {
			return apierr.New(422, "Connection test failed. Check all endpoints, TLS and token permissions. Nothing saved.")
		}
		if req.Operation == "test" {
			outcome = "ok"
			c.json(200, map[string]any{"ok": true, "message": "All endpoints answered."})
			return nil
		}
	}
	created := ""
	if req.Operation != "remove" && p.PanelCredential == "pending" {
		created, err = config.StoreClusterSecret(s.Cfg.DataDir, p.TokenSecret, p.PowerSecret)
		if err != nil {
			return apierr.New(500, "Cannot save credential")
		}
		p.PanelCredential = created
	}
	if err = s.Poller.SaveConnection(req.ID, old, next); err != nil {
		if created != "" {
			_ = config.DropClusterSecret(s.Cfg.DataDir, created)
		}
		if errors.Is(err, config.ErrProxmoxChanged) {
			return apierr.New(409, "Settings changed. Refresh Host management.")
		}
		return apierr.New(500, "Cannot apply Proxmox settings. Check for duplicate IDs and prefixes.")
	}
	msg := "Connection saved. Polling updated."
	if req.Operation == "remove" {
		msg = "Connection removed from Fairy."
	}
	if previous != "" && (created != "" || req.Operation == "remove") {
		if config.DropClusterSecret(s.Cfg.DataDir, previous) != nil {
			msg += " Previous credential file could not be deleted."
		}
	}
	outcome = "ok"
	c.json(200, map[string]any{"ok": true, "message": msg})
	return nil
}

func credentialSource(p config.Proxmox) string {
	if p.PanelCredential != "" {
		return "Panel"
	}
	return "Environment"
}
