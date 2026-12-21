package poller

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/n3ptune-cpu/Fairy-dashboard/internal/config"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/normalise"
)

// Prepare a separate client. A failed check must never replace a live credential.
func (p *Poller) prepareConnection(c config.Proxmox) (*httpBackend, error) {
	b := &httpBackend{p: p, pve: map[string]*http.Client{}, pveSecrets: map[string]string{}, powerSecrets: map[string]string{}}
	if err := b.SetProxmox(c); err != nil {
		return nil, err
	}
	if b.pveSecrets[c.ID] == "" {
		return nil, errors.New("missing token")
	}
	return b, nil
}
func (p *Poller) TestConnection(ctx context.Context, c config.Proxmox) error {
	b, err := p.prepareConnection(c)
	if err != nil {
		return err
	}
	client := b.pve[c.ID]
	defer client.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	for _, base := range c.URLs {
		raw, e := getBody(ctx, client, strings.TrimRight(base, "/")+"/api2/json/cluster/resources", b.pveAuth(c), 4*time.Second, maxProxmoxBody)
		if e != nil {
			return e
		}
		var limit normalise.ProxmoxLimit
		if _, e = decodePVEResources(raw, &limit); e != nil {
			return e
		}
	}
	return nil
}

// Serialize changes with polling, paired nodes and power calls. Check and prepare
// the replacement before the durable write. A scheduler job reads current settings.
func (p *Poller) SaveConnection(id string, old, next config.ProxmoxList) error {
	p.clusterChange.Lock()
	defer p.clusterChange.Unlock()
	paired := config.ProxmoxList{}
	for _, other := range p.Clusters() {
		if other.Managed {
			paired = append(paired, other)
		}
	}
	if err := config.CheckClusterList(append(slices.Clone(next), paired...)); err != nil {
		return err
	}
	index := slices.IndexFunc(next, func(c config.Proxmox) bool { return c.ID == id })
	var prepared *httpBackend
	live, real := p.Backend.(*httpBackend)
	if real && index >= 0 {
		var err error
		prepared, err = p.prepareConnection(next[index])
		if err != nil {
			return err
		}
	}
	if err := config.SaveProxmox(p.Cfg.DataDir, old, next); err != nil {
		return err
	}
	if index < 0 {
		p.removeCluster(id, false)
		return nil
	}
	c := next[index]
	if !real {
		p.removeCluster(id, false)
		return p.addCluster(c)
	}
	_, existing := p.ClusterCfg(id)
	live.pveMu.Lock()
	if client := live.pve[id]; client != nil {
		client.CloseIdleConnections()
	}
	live.pve[id], live.pveSecrets[id], live.powerSecrets[id] = prepared.pve[id], prepared.pveSecrets[id], prepared.powerSecrets[id]
	live.pveMu.Unlock()
	p.clustersMu.Lock()
	p.clusters[id] = c
	p.Cfg.Proxmox = append(slices.Clone(next), paired...)
	p.clustersMu.Unlock()
	p.relink()
	if !existing {
		p.idsMu.Lock()
		p.clusterIDs[id] = []string{}
		p.idsMu.Unlock()
		p.Scheduler.Add(p.proxmoxJob(c))
	}
	p.Scheduler.Kick("proxmox:" + id)
	return nil
}

func (p *Poller) ImportCredentials(c config.Proxmox) (string, string, error) {
	b, err := p.prepareConnection(c)
	if err != nil || !config.ValidClusterSecret(b.pveSecrets[c.ID]) {
		return "", "", errors.New("read credential unavailable")
	}
	return b.pveSecrets[c.ID], b.powerSecrets[c.ID], nil
}
