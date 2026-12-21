package poller

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/n3ptune-cpu/Fairy-agent/pkg/configutil"
	"github.com/n3ptune-cpu/Fairy-agent/pkg/devices"
	"github.com/n3ptune-cpu/Fairy-agent/pkg/power"
	"github.com/n3ptune-cpu/Fairy-agent/pkg/redact"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/apierr"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/config"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/jsonx"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/model"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/normalise"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/textsafe"
)

type httpBackend struct {
	p            *Poller
	tokMu        sync.RWMutex // agentTokens changes when hosts are added in the panel
	pveMu        sync.RWMutex // pve / pveSecrets / powerSecrets change when Proxmox nodes are added in the panel
	pve          map[string]*http.Client
	pveSecrets   map[string]string
	powerSecrets map[string]string
	agentTokens  map[string]agentTokens
	agents       *http.Client
}

// agentTokens is what the backend keeps for one agent id: the tokens of the entry the panel has under that id
// now, and the address they belong to (tokensFor). control is "" for an agent without a control token.
type agentTokens struct {
	url           string // config.Agent.URL of the entry, as it stands there
	read, control string
}

func newHTTPBackend(p *Poller) (*httpBackend, error) {
	cfg := p.Cfg
	b := &httpBackend{p: p, pve: map[string]*http.Client{}, pveSecrets: map[string]string{},
		powerSecrets: map[string]string{}, agentTokens: map[string]agentTokens{},
		agents: agentClient()}
	// Resolve every agent token at startup: a missing/short token is a config error.
	for _, a := range cfg.Agents {
		if err := b.SetAgentTokens(a); err != nil {
			return nil, err
		}
	}
	for _, c := range cfg.Proxmox { // one client per cluster: each has its own CA / verify setting and token
		if err := b.SetProxmox(c); err != nil {
			return nil, err
		}
	}
	return b, nil
}

// agentClient is the client for every request to an agent: never via a proxy, never following a redirect,
// timeouts per request through the context. It has a transport of its own (the device code's LAN transport is
// shared by everything in the process), so the limit on an answer's headers is the panel's: maxAgentHeader
// instead of the 10 MiB net/http takes by default, which are read before the limit on the body applies.
func agentClient() *http.Client {
	cl := devices.TLSClient(0, nil) // a LAN transport of its own, default TLS settings
	cl.CheckRedirect = noRedirect
	if tr, ok := cl.Transport.(*http.Transport); ok {
		tr.MaxResponseHeaderBytes = maxAgentHeader
	}
	return cl
}

// SetProxmox builds a cluster's HTTP client (its CA, verify setting and certificate name) and resolves its
// tokens: from the environment, or for a node added in the panel from its managed secret.
func (b *httpBackend) SetProxmox(c config.Proxmox) error {
	tc, err := power.TLSConfig(c.Verify(), c.CAFile)
	if err != nil {
		return fmt.Errorf("proxmox %s: %w", c.ID, err)
	}
	if c.TLSServerName != "" {
		tc.ServerName = c.TLSServerName
	}
	var secret, powerSecret string
	switch {
	case c.Managed || c.PanelCredential != "":
		secret = c.TokenSecret
	case c.TokenSecretEnv != "":
		if secret, err = configutil.EnvSecret(c.TokenSecretEnv, "proxmox "+c.ID, 1); err != nil {
			return err
		}
	default:
		secret = b.p.Secrets.ProxmoxTokenSecret
	}
	if c.PanelCredential != "" {
		powerSecret = c.PowerSecret
	} else if c.PowerTokenID != "" && c.PowerTokenSecretEnv != "" { // separate token: VM.PowerMgmt only
		if powerSecret, err = configutil.EnvSecret(c.PowerTokenSecretEnv, "proxmox "+c.ID+" power", 1); err != nil {
			return err
		}
	}
	cl := devices.TLSClient(0, tc)
	cl.CheckRedirect = noRedirect
	if tr, ok := cl.Transport.(*http.Transport); ok {
		tr.MaxResponseHeaderBytes = maxProxmoxHeader // net/http's default would take 10 MiB of headers
	}
	b.pveMu.Lock()
	defer b.pveMu.Unlock()
	b.pve[c.ID], b.pveSecrets[c.ID] = cl, secret
	delete(b.powerSecrets, c.ID)
	if powerSecret != "" {
		b.powerSecrets[c.ID] = powerSecret
	}
	return nil
}

// noRedirect makes a client hand a redirect back as the answer instead of following it. The Proxmox API never
// redirects; whatever answers in its place with a 3xx could otherwise send the panel (up to 10 steps, also to
// plain http, and with the API token when the host name stays the same) wherever it likes. The client for
// agents (devices.LANClient) has the same setting.
func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// ForgetProxmox drops a cluster's client and tokens (a node removed in the panel).
func (b *httpBackend) ForgetProxmox(id string) {
	b.pveMu.Lock()
	defer b.pveMu.Unlock()
	delete(b.pve, id)
	delete(b.pveSecrets, id)
	delete(b.powerSecrets, id)
}

// pveClient returns a cluster's client and read / power secrets.
func (b *httpBackend) pveClient(id string) (*http.Client, string, string) {
	b.pveMu.RLock()
	defer b.pveMu.RUnlock()
	return b.pve[id], b.pveSecrets[id], b.powerSecrets[id]
}

// How much of an answer the panel reads. An agent is a machine the panel does not control: its answers (a
// /metrics report is a few KiB, the process list at most 200 rows) get 1 MiB. A Proxmox API is not more
// trusted than that (N1: a node added in the panel supplies its own API address, token and CA), so it gets
// limits of the same kind: cluster/resources, which lists every node, guest and storage of the cluster, 4 MiB
// (a row is 300 to 600 bytes: several thousand rows, far more than the rows the panel takes, see
// normalise.MaxProxmoxNodes / MaxProxmoxGuests), every other answer (a node's status, a power request) 256
// KiB, and 64 KiB of headers. A longer answer is refused as "invalid response", never read to its end.
const (
	maxAgentBody      = 1 << 20
	maxAgentHeader    = 64 << 10
	maxProxmoxBody    = 4 << 20
	maxProxmoxSmall   = 256 << 10
	maxProxmoxHeader  = 64 << 10
	maxErrorBody      = 64 << 10 // how much of an answer with an error status is parsed for its message
	maxParallelDecode = 2        // answers decoded into generic JSON at the same time (see decodeJSON)
)

// decodeGate bounds how many answers are decoded into generic JSON at once. Decoding costs many times the
// size of the answer while it runs (1 MiB of "{},{},{}..." is about 60 MiB of small maps), so several machines
// answering their largest allowed body in the same second must not add up; they take turns instead, and a turn
// lasts milliseconds.
var decodeGate = make(chan struct{}, maxParallelDecode)

// decodeJSON is where the answer of an agent (and every answer of a Proxmox API that is not its resource list,
// see decodePVEResources) becomes a value the panel works with. Every text in it is cleaned here, once, for
// everything that follows (textsafe.CleanJSON: no control characters, escape sequences or direction overrides,
// line breaks as spaces): the normaliser, the pass-through answers of the fan and helper routes, the error
// texts that reach the page, the audit log and a notification.
func decodeJSON(body []byte, v *jsonx.M) error {
	decodeGate <- struct{}{}
	defer func() { <-decodeGate }()
	if err := json.Unmarshal(body, v); err != nil {
		return err
	}
	textsafe.CleanJSON(*v)
	return nil
}

// readBody reads at most max bytes of an answer; ok is false when the answer is longer.
func readBody(r io.Reader, max int64) (body []byte, ok bool, err error) {
	body, err = io.ReadAll(io.LimitReader(r, max+1))
	if int64(len(body)) > max {
		return nil, false, err
	}
	return body, true, err
}

func getJSON(ctx context.Context, c *http.Client, u string, hdr map[string]string, timeout time.Duration, maxBody int64) (jsonx.M, int, error) {
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, 0, devices.Errf("invalid url")
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	var out jsonx.M
	body, fits, err := readBody(resp.Body, maxBody)
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if !fits {
		return nil, resp.StatusCode, devices.Errf("invalid response")
	}
	if resp.StatusCode >= 400 {
		if len(body) <= maxErrorBody {
			_ = decodeJSON(body, &out)
		}
		return out, resp.StatusCode, &devices.HTTPStatusError{Code: resp.StatusCode}
	}
	if resp.StatusCode >= 300 { // a redirect is not followed, and it is not an answer either
		return nil, resp.StatusCode, &devices.HTTPStatusError{Code: resp.StatusCode}
	}
	if len(body) > 0 {
		if err := decodeJSON(body, &out); err != nil {
			return nil, resp.StatusCode, devices.Errf("invalid response")
		}
	}
	return out, resp.StatusCode, nil
}

// getBody is getJSON without the decoding: the answer's bytes (at most maxBody), for an answer that is decoded
// row by row.
func getBody(ctx context.Context, c *http.Client, u string, hdr map[string]string, timeout time.Duration, maxBody int64) ([]byte, error) {
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, devices.Errf("invalid url")
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 { // an error, or a redirect (not followed): its body is not read
		return nil, &devices.HTTPStatusError{Code: resp.StatusCode}
	}
	body, fits, err := readBody(resp.Body, maxBody)
	if err != nil {
		return nil, err
	}
	if !fits {
		return nil, devices.Errf("invalid response")
	}
	return body, nil
}

// pveRow is one row of cluster/resources: the fields the panel uses, each as raw JSON. Everything else in a
// row is skipped by the decoder without being built, and a field that is not a plain value (a list or an
// object where a name or a number belongs) is dropped: a row costs what its used values cost, whatever else
// the API puts into it.
type pveRow struct {
	Type     json.RawMessage `json:"type"`
	Node     json.RawMessage `json:"node"`
	ID       json.RawMessage `json:"id"`
	Name     json.RawMessage `json:"name"`
	Status   json.RawMessage `json:"status"`
	Tags     json.RawMessage `json:"tags"`
	VMID     json.RawMessage `json:"vmid"`
	Template json.RawMessage `json:"template"`
	CPU      json.RawMessage `json:"cpu"`
	MaxCPU   json.RawMessage `json:"maxcpu"`
	Mem      json.RawMessage `json:"mem"`
	MaxMem   json.RawMessage `json:"maxmem"`
	Disk     json.RawMessage `json:"disk"`
	MaxDisk  json.RawMessage `json:"maxdisk"`
	NetIn    json.RawMessage `json:"netin"`
	NetOut   json.RawMessage `json:"netout"`
	Uptime   json.RawMessage `json:"uptime"`
}

// maxPVEText is how much of a text field of a row is kept at this stage (the normaliser cuts each to its own,
// shorter limit).
const maxPVEText = 8 << 10

// plain is a raw JSON value as a plain value: a text (cleaned and cut to maxPVEText), a number, a bool; nil for null, a
// list, an object or anything that does not parse.
func plain(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	switch raw[0] {
	case '"':
		var v string
		if json.Unmarshal(raw, &v) != nil {
			return nil
		}
		return normalise.ClipText(v, maxPVEText)
	case 't', 'f':
		var v bool
		if json.Unmarshal(raw, &v) != nil {
			return nil
		}
		return v
	case '[', '{', 'n':
		return nil
	}
	var v float64
	if json.Unmarshal(raw, &v) != nil {
		return nil
	}
	return v
}

func (r pveRow) fields() jsonx.M {
	m := jsonx.M{}
	for k, raw := range map[string]json.RawMessage{"type": r.Type, "node": r.Node, "id": r.ID, "name": r.Name, "status": r.Status,
		"tags": r.Tags, "vmid": r.VMID, "template": r.Template, "cpu": r.CPU, "maxcpu": r.MaxCPU, "mem": r.Mem, "maxmem": r.MaxMem,
		"disk": r.Disk, "maxdisk": r.MaxDisk, "netin": r.NetIn, "netout": r.NetOut, "uptime": r.Uptime} {
		if v := plain(raw); v != nil {
			m[k] = v
		}
	}
	return m
}

// decodePVEResources reads a cluster/resources answer ({"data": [row, ...]}) row by row and returns the rows
// the panel takes (limit decides: nodes and guests up to their limits). The answer is never decoded as a
// whole: what stays in memory is the taken rows with their used fields, and a row that is not taken costs
// nothing.
func decodePVEResources(body []byte, limit *normalise.ProxmoxLimit) ([]jsonx.M, error) {
	bad := devices.Errf("invalid response")
	dec := json.NewDecoder(bytes.NewReader(body))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, bad
	}
	var rows []jsonx.M
	found := false
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, bad
		}
		if key != "data" || found {
			var skip json.RawMessage
			if dec.Decode(&skip) != nil {
				return nil, bad
			}
			continue
		}
		found = true
		if t, err := dec.Token(); err != nil || t != json.Delim('[') {
			return nil, bad
		}
		for dec.More() {
			var r pveRow
			if dec.Decode(&r) != nil {
				return nil, bad
			}
			typ, _ := plain(r.Type).(string)
			tmpl := jsonx.Truthy(plain(r.Template))
			if limit.Take(typ, tmpl) {
				rows = append(rows, r.fields())
			}
		}
		if t, err := dec.Token(); err != nil || t != json.Delim(']') {
			return nil, bad
		}
	}
	if t, err := dec.Token(); err != nil || t != json.Delim('}') || !found {
		return nil, bad
	}
	if _, err := dec.Token(); err != io.EOF { // one JSON document, nothing after it
		return nil, bad
	}
	return rows, nil
}

func (b *httpBackend) pveAuth(c config.Proxmox) map[string]string {
	_, secret, _ := b.pveClient(c.ID)
	return map[string]string{"Authorization": "PVEAPIToken=" + c.TokenID + "=" + secret}
}

func (b *httpBackend) FetchProxmox(ctx context.Context, pve config.Proxmox, timeout time.Duration) ([]jsonx.M, error) {
	var last error = errors.New("no proxmox urls")
	cl, _, _ := b.pveClient(pve.ID)
	if cl == nil {
		return nil, errors.New("proxmox " + pve.ID + " is not configured")
	}
	for _, base := range pve.URLs { // failover across cluster nodes
		body, err := getBody(ctx, cl, strings.TrimRight(base, "/")+"/api2/json/cluster/resources", b.pveAuth(pve), timeout, maxProxmoxBody)
		if err != nil {
			last = err
			continue
		}
		limit := normalise.ProxmoxLimit{IncludeTemplates: pve.IncludeTemplates}
		rows, err := decodePVEResources(body, &limit)
		if err != nil {
			last = err
			continue
		}
		b.p.noteProxmoxLimit(pve.ID, limit)
		return rows, nil
	}
	return nil, last
}

func (b *httpBackend) FetchNodeStatus(ctx context.Context, pve config.Proxmox, node string) (jsonx.M, error) {
	u := strings.TrimRight(pve.URLs[0], "/") + "/api2/json/nodes/" + url.PathEscape(node) + "/status"
	cl, _, _ := b.pveClient(pve.ID)
	if cl == nil {
		return nil, errors.New("proxmox " + pve.ID + " is not configured")
	}
	d, _, err := getJSON(ctx, cl, u, b.pveAuth(pve), 0, maxProxmoxSmall)
	if err != nil {
		return nil, err
	}
	return jsonx.Obj(d, "data"), nil
}

// PVEPower: POST with the separate power token. Fails over across the cluster's URLs only on connection errors,
// so an action is never sent twice.
func (b *httpBackend) PVEPower(ctx context.Context, clusterID, path string, data url.Values) (any, error) {
	b.p.clusterChange.RLock()
	defer b.p.clusterChange.RUnlock()
	pve, _ := b.p.ClusterCfg(clusterID)
	cl, _, secret := b.pveClient(clusterID)
	if secret == "" || pve.PowerTokenID == "" || cl == nil {
		return nil, apierr.New(409, "no power token configured")
	}
	segs := strings.Split(path, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	safe := strings.Join(segs, "/")
	last := "no urls"
	timeout := time.Duration((b.p.Cfg.RequestTimeout + 6) * float64(time.Second))
	for _, base := range pve.URLs {
		cctx, cancel := context.WithTimeout(ctx, timeout)
		req, err := http.NewRequestWithContext(cctx, http.MethodPost, strings.TrimRight(base, "/")+"/api2/json"+safe,
			strings.NewReader(data.Encode()))
		if err != nil { // a malformed URL in config.yaml: try the next one (used to be a nil-pointer panic)
			cancel()
			last = "invalid url"
			continue
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Authorization", "PVEAPIToken="+pve.PowerTokenID+"="+secret)
		resp, err := cl.Do(req)
		if err != nil {
			cancel()
			var ne interface{ Timeout() bool }
			if errors.As(err, &ne) && ne.Timeout() {
				return nil, apierr.New(502, "proxmox: timeout") // may have been delivered: never resend
			}
			last = devices.Describe(err)
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, maxProxmoxSmall))
		resp.Body.Close()
		cancel()
		if resp.StatusCode == 403 { // Proxmox answered: 424, not 502 (see apierr.Upstream)
			return nil, apierr.New(apierr.Upstream, "proxmox refused the power token (needs VM.PowerMgmt / Sys.PowerMgmt)")
		}
		if resp.StatusCode >= 300 { // also a redirect (not followed): the action was not carried out
			return nil, apierr.Errf(apierr.Upstream, "proxmox: http %d", resp.StatusCode)
		}
		var out jsonx.M
		_ = decodeJSON(body, &out)
		return out["data"], nil
	}
	return nil, apierr.New(502, "proxmox: "+last)
}

// SetAgentTokens resolves an agent's tokens: from the environment (config.yaml's token_env /
// control_token_env), or for a host added in the panel from its managed secrets.
func (b *httpBackend) SetAgentTokens(a config.Agent) error {
	var t, ct string
	if a.Managed {
		t, ct = a.Token, a.ControlToken
		if len(t) < 24 || (ct != "" && len(ct) < 24) {
			return fmt.Errorf("agent %s: managed tokens too short", a.ID)
		}
	} else {
		var err error
		if t, err = configutil.EnvSecret(a.TokenEnv, "agent "+a.ID, 24); err != nil {
			return err
		}
		if env := a.ControlEnv(); env != "" {
			if ct, err = configutil.EnvSecret(env, "agent "+a.ID+" control", 24); err != nil {
				return err
			}
		}
	}
	if ct != "" && ct == t {
		return fmt.Errorf("agent %s: control token must differ from the read token", a.ID)
	}
	b.tokMu.Lock()
	defer b.tokMu.Unlock()
	b.agentTokens[a.ID] = agentTokens{url: a.URL, read: t, control: ct}
	return nil
}

// ForgetAgent drops a removed agent's tokens.
func (b *httpBackend) ForgetAgent(id string) {
	b.tokMu.Lock()
	defer b.tokMu.Unlock()
	delete(b.agentTokens, id)
}

// errNotThisEntry is the error of a request that was not made: the backend has no tokens for the entry it was
// to go to (tokensFor).
var errNotThisEntry = devices.Errf("this host's entry in the panel was removed or replaced: nothing was sent")

// tokensFor returns the tokens for a request to the agent entry a, and whether there are any: only when the
// entry the backend has under a's id is the one a's address belongs to.
//
// The tokens were looked up by the agent's id alone, when the request was made, and the request went to the
// address in the entry the caller had in hand. A host can be removed or paired again at any moment (Re-pair:
// Remove, then Add, and the id may then be another machine at another address), and a caller can still have
// the entry of before: the scheduler lets a poll job that was picked run, and a handler reads the entry and
// sends a moment later. Such a request carried the NEW entry's token to the OLD address: the read token with
// a poll, and the control token with a control request (fourth review of build 14, F4). The machine at the old
// address is one the admin has just taken out of the panel.
//
// So a token goes only to the address it was stored with. A request for an entry whose address is another
// than the one on record, or whose id has no tokens any more (between the two halves of a Re-pair; it used to
// leave with an empty token), is not made at all (errNotThisEntry; for a control request NotSent: it never
// left the panel). A Re-pair of the same machine keeps its address: a request made with the entry of before
// then carries the tokens the machine has now.
func (b *httpBackend) tokensFor(a config.Agent) (agentTokens, bool) {
	b.tokMu.RLock()
	defer b.tokMu.RUnlock()
	t, ok := b.agentTokens[a.ID]
	if !ok || t.url != a.URL {
		return agentTokens{}, false
	}
	return t, true
}

func (b *httpBackend) agentURL(a config.Agent, path string) string {
	return strings.TrimRight(a.URL, "/") + path
}

// FetchAgentMetrics is one poll of an agent. An error of a request in which the machine itself took part is
// wrapped in reachedError, so that the poller can tell "the machine is on and its agent gave nothing usable"
// from silence (lifeSign): the machine completed a connection opened for this request (ConnectDone without an
// error: its network stack answered the handshake now), or it sent at least one byte of an answer.
func (b *httpBackend) FetchAgentMetrics(ctx context.Context, a config.Agent, timeout time.Duration) (jsonx.M, error) {
	var connected, answered atomic.Bool
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		ConnectDone: func(_, _ string, err error) {
			if err == nil {
				connected.Store(true)
			}
		},
		GotFirstResponseByte: func() { answered.Store(true) },
	})
	tok, ok := b.tokensFor(a)
	if !ok {
		return nil, errNotThisEntry
	}
	d, _, err := getJSON(ctx, b.agents, b.agentURL(a, "/metrics"), map[string]string{"Authorization": "Bearer " + tok.read}, timeout, maxAgentBody)
	if err == nil && !agentMetrics(d) {
		d, err = nil, devices.Errf("invalid response")
	}
	if err != nil && (connected.Load() || answered.Load()) {
		err = &reachedError{err: err, answered: answered.Load()}
	}
	return d, err
}

// agentMetrics reports whether a 200 answer to /metrics is an agent's. JSON alone is not enough: another
// service at the agent's address (a wrong URL, a device that took the address over) that answers 200 with
// {"a":"b"} used to make the host "online" with empty readings, and it never went offline (bug run of audit
// 5, r2-b1-01). Every fairy-agent build since the first one sends "agent_version" as a text (a build made by
// hand: "dev") and "platform" as an object (also with hide_host_details), whatever else is switched on or
// off; an answer without them is "invalid response", like one that is not JSON. Nothing else is asked for,
// and no value is looked at, so an agent that adds or drops other fields is not turned away.
func agentMetrics(d jsonx.M) bool {
	_, version := d["agent_version"].(string)
	_, platform := d["platform"].(map[string]any)
	return version && platform
}

func (b *httpBackend) FetchProcesses(ctx context.Context, a config.Agent, sid string, limit int, sortBy string) (model.ProcessList, error) {
	tok, ok := b.tokensFor(a)
	if !ok {
		return model.ProcessList{}, errNotThisEntry
	}
	q := url.Values{"limit": {strconv.Itoa(limit)}, "sort": {sortBy}}
	d, code, err := getJSON(ctx, b.agents, b.agentURL(a, "/processes?"+q.Encode()),
		map[string]string{"Authorization": "Bearer " + tok.read}, time.Duration((b.p.Cfg.RequestTimeout+2)*float64(time.Second)), maxAgentBody)
	if code == 403 && jsonx.S(d, "code") == "processes_disabled" {
		return model.ProcessList{SystemID: sid, DisabledByHost: true, Sort: sortBy, Processes: []model.Process{}}, nil
	}
	if err != nil {
		return model.ProcessList{}, err
	}
	return DecodeProcessList(d, sid)
}

// Limits for an agent's process list: the panel asks for at most 200 rows.
const (
	maxProcesses   = 500
	maxProcName    = 256
	maxProcGPUs    = 16
	maxProcCmdline = 300
	// maxProcCmdlineIn is how much of a command line is looked at before it is redacted and cut to maxProcCmdline.
	maxProcCmdlineIn = 4096
)

// DecodeProcessList validates an agent /processes payload and bounds its rows and texts.
func DecodeProcessList(d jsonx.M, sid string) (model.ProcessList, error) {
	if l, ok := d["processes"].([]any); ok && len(l) > maxProcesses {
		c := make(jsonx.M, len(d))
		for k, v := range d {
			c[k] = v
		}
		c["processes"] = l[:maxProcesses]
		d = c
	}
	b, _ := json.Marshal(d)
	var pl model.ProcessList
	if err := json.Unmarshal(b, &pl); err != nil {
		return pl, devices.Errf("invalid response")
	}
	pl.SystemID = sid
	if pl.Sort == "" {
		pl.Sort = "cpu"
	}
	pl.Sort = normalise.ClipText(pl.Sort, 16)
	clip := func(p **string, n int) {
		if *p != nil {
			if v := normalise.ClipText(**p, n); v != **p {
				*p = &v
			}
		}
	}
	for i := range pl.Processes { // defence in depth: agents redact too, but some are not ours to trust
		pr := &pl.Processes[i]
		if p := pr.Cmdline; p != nil {
			in := *p
			if len(in) > maxProcCmdlineIn { // the redaction's patterns are not run over megabytes of text
				in = strings.ToValidUTF8(in[:maxProcCmdlineIn], "")
			}
			v := redact.Cmdline(textsafe.Clean(in), maxProcCmdline)
			pr.Cmdline = &v
		}
		clip(&pr.Name, maxProcName)
		clip(&pr.Username, maxProcName)
		clip(&pr.Status, 32)
		if len(pr.GPUMemByGPU) > maxProcGPUs {
			pr.GPUMemByGPU = pr.GPUMemByGPU[:maxProcGPUs]
		}
	}
	model.Normalize(&pl)
	return pl, nil
}

// NotSent is the error of a request to an agent that never left the panel: no connection to the agent could be
// had (refused, no route, no answer to the attempt to connect, a name that does not resolve). Every other
// failure of a request leaves open whether the agent got it: the request was written to a connection, or may
// have been, and no usable answer came back. For a control request that difference matters (a wake, an
// update or a shutdown whose answer was lost may be happening), so the backend says which it is.
type NotSent struct{ Err error }

func (e *NotSent) Error() string { return e.Err.Error() }
func (e *NotSent) Unwrap() error { return e.Err }

// agentWait is how long a request to an agent may take: request_timeout + 8 s (a BMC asked through PowerShell
// is slow), or the longer wait the caller asked for with this one request (WithAgentWait).
func (b *httpBackend) agentWait(ctx context.Context) time.Duration {
	wait := time.Duration((b.p.Cfg.RequestTimeout + 8) * float64(time.Second))
	if own, ok := AgentWait(ctx); ok && own > wait {
		wait = own
	}
	return wait
}

func (b *httpBackend) AgentRequest(ctx context.Context, a config.Agent, method, path string, body any) (int, jsonx.M, error) {
	toks, ok := b.tokensFor(a)
	if !ok {
		return 0, nil, &NotSent{Err: errNotThisEntry}
	}
	tok := toks.read
	if method == http.MethodPost {
		tok = toks.control
	}
	var rd io.Reader
	if body != nil {
		bb, _ := json.Marshal(body)
		rd = strings.NewReader(string(bb))
	}
	cctx, cancel := context.WithTimeout(ctx, b.agentWait(ctx))
	defer cancel()
	var gotConn atomic.Bool // a connection (new or kept) was handed to the request: from then on it may have left
	cctx = httptrace.WithClientTrace(cctx, &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { gotConn.Store(true) }})
	req, err := http.NewRequestWithContext(cctx, method, b.agentURL(a, path), rd)
	if err != nil {
		return 0, nil, &NotSent{Err: devices.Errf("invalid url")}
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := b.agents.Do(req)
	if err != nil {
		if !gotConn.Load() {
			err = &NotSent{Err: err}
		}
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, fits, _ := readBody(resp.Body, maxAgentBody)
	if !fits {
		return resp.StatusCode, nil, devices.Errf("invalid response")
	}
	out := jsonx.M{}
	if len(raw) > 0 {
		if err := decodeJSON(raw, &out); err != nil {
			return resp.StatusCode, nil, devices.Errf("invalid response")
		}
	}
	// "Too many requests": when to ask again is in the Retry-After header (an agent's request budgets: 60;
	// too_many_challenges: 1 to 90). It is handed on as "retry_after_s", so the page can say "try again in N s".
	if resp.StatusCode == http.StatusTooManyRequests {
		if n, err := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After"))); err == nil && n >= 1 && n <= 3600 {
			out["retry_after_s"] = float64(n)
		}
	}
	return resp.StatusCode, out, nil
}
