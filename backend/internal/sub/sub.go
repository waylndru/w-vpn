// Package sub downloads subscriptions and turns them into servers. It
// understands Xray JSON (a single config or Remnawave's array of configs),
// base64 link lists and plain link lists.
package sub

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/waylndru/w-vpn-mikrotik/internal/links"
	"github.com/waylndru/w-vpn-mikrotik/internal/store"
)

type Identity struct {
	UserAgent   string
	SendHWID    bool
	HWID        string
	DeviceOS    string
	OSVersion   string
	DeviceModel string
}

type Meta struct {
	Upload, Download, Total, Expire int64
	Title, SupportURL, WebPageURL   string
	Announce                        string
	UpdateIntervalHours             int
}

// Remnawave sends a full config per host, each with all routing rules, so a
// big subscription runs to megabytes.
const maxBody = 32 << 20

type Result struct {
	Servers []store.Server
	Errors  []string // lines that could not be parsed
	Meta    Meta
	URL     string // the address that answered (with /json, or as given)
}

// Fetch downloads a subscription. It first asks for Xray JSON at <url>/json:
// Remnawave answers that path with Xray JSON whatever its response rules say
// about the User-Agent (unless access by path is turned off), and only Xray
// JSON keeps the panel's routing, DNS and balancers. Anything else there (an
// error, links, a page) means the server does not offer it, and the address
// is fetched as given. hadJSON: this subscription gave Xray JSON before. Then
// a moment's failure there is an error: links instead would drop the panel's
// routing and balancers, and the selected server with them.
func Fetch(ctx context.Context, client *http.Client, rawURL string, id Identity, hadJSON bool) (*Result, error) {
	if ju := jsonURL(rawURL); ju != "" {
		res, err := fetchOnce(ctx, client, ju, id)
		if err == nil && hasJSON(res) {
			return res, nil
		}
		if hadJSON && errors.As(err, new(temporary)) {
			return nil, err
		}
	}
	return fetchOnce(ctx, client, rawURL, id)
}

// temporary marks an error that does not tell what the server offers: no
// connection, or an answer like "come back later".
type temporary struct{ error }

func (t temporary) Unwrap() error { return t.error }

func temporaryStatus(code int) bool {
	return code >= 500 || code == http.StatusTooManyRequests || code == http.StatusRequestTimeout
}

// jsonURL appends /json to the path, keeping any query; "" if the address
// already asks for a client type.
func jsonURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	// work on the escaped path, so encoded characters stay as they were
	ep := strings.TrimSuffix(u.EscapedPath(), "/")
	switch ep[strings.LastIndex(ep, "/")+1:] {
	case "", "json", "v2ray-json", "mihomo", "clash", "stash", "singbox":
		return ""
	}
	path, err := url.PathUnescape(ep + "/json")
	if err != nil {
		return ""
	}
	u.Path, u.RawPath = path, ep+"/json"
	return u.String()
}

func hasJSON(res *Result) bool {
	for _, s := range res.Servers {
		if s.Kind == store.KindJSON {
			return true
		}
	}
	return false
}

// Mask hides the parts of a subscription address that give access to it, in
// a message that goes to the log: long path segments, the query, a password.
func Mask(msg, rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return strings.ReplaceAll(msg, rawURL, "…")
	}
	hide := []string{u.RawQuery, u.User.String()}
	for _, p := range []string{u.EscapedPath(), u.Path} {
		segs := strings.Split(strings.Trim(p, "/"), "/")
		for i, seg := range segs {
			if len(seg) >= 8 || (i == len(segs)-1 && len(seg) >= 4) {
				hide = append(hide, seg)
			}
		}
	}
	for _, h := range hide {
		if h != "" {
			msg = strings.ReplaceAll(msg, h, "…")
		}
	}
	return msg
}

func fetchOnce(ctx context.Context, client *http.Client, rawURL string, id Identity) (*Result, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", id.UserAgent)
	req.Header.Set("Accept", "*/*")
	if id.SendHWID && id.HWID != "" {
		req.Header.Set("x-hwid", id.HWID)
		req.Header.Set("x-device-os", id.DeviceOS)
		req.Header.Set("x-ver-os", id.OSVersion)
		req.Header.Set("x-device-model", id.DeviceModel)
	}
	resp, err := client.Do(req)
	if err != nil {
		// net/http puts the address in the error, after a redirect a new one
		var ue *url.Error
		if errors.As(err, &ue) {
			err = fmt.Errorf("%s: %w", req.URL.Host, ue.Err)
		}
		return nil, temporary{err}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, temporary{err}
	}
	if resp.StatusCode != http.StatusOK {
		snippet := strings.TrimSpace(string(body))
		if len(snippet) > 200 {
			snippet = snippet[:200]
		}
		err := fmt.Errorf("HTTP %d: %s", resp.StatusCode, snippet)
		if temporaryStatus(resp.StatusCode) {
			err = temporary{err}
		}
		return nil, err
	}
	res, err := ParseBody(body)
	if err != nil {
		return nil, err
	}
	res.Meta = parseMeta(resp.Header)
	res.URL = rawURL
	return res, nil
}

// ParseBody also serves manual imports: pasted links, a pasted Xray config or
// a pasted array of configs.
func ParseBody(body []byte) (*Result, error) {
	body = bytes.TrimSpace(bytes.TrimPrefix(body, []byte("\xef\xbb\xbf")))
	if len(body) == 0 {
		return nil, errors.New("empty response")
	}
	if body[0] == '{' || body[0] == '[' {
		return parseXrayJSON(body)
	}
	text := string(body)
	if !containsLink(text) {
		if dec, err := links.DecodeB64(strings.Join(strings.Fields(text), "")); err == nil && containsLink(string(dec)) {
			text = string(dec)
		} else if strings.Contains(text, "proxies:") {
			return nil, errors.New("got a Clash/Mihomo YAML; set a User-Agent the panel answers with links or Xray JSON")
		} else {
			return nil, errors.New("no supported links found")
		}
	}
	res := &Result{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}
		p, err := links.Parse(line)
		if err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", short(line), err))
			continue
		}
		res.Servers = append(res.Servers, FromParsed(p, line))
	}
	if len(res.Servers) == 0 {
		if len(res.Errors) > 0 {
			return nil, errors.New(res.Errors[0])
		}
		return nil, errors.New("no servers found")
	}
	return res, nil
}

func FromParsed(p *links.Parsed, link string) store.Server {
	ob, _ := json.Marshal(p.Outbound)
	return store.Server{
		ID: store.NewID(), Name: p.Name, Kind: store.KindLink, Link: link, Outbound: ob,
		Protocol: p.Protocol, Transport: p.Transport, Security: p.Security,
		Address: p.Address, Port: p.Port,
	}
}

func parseXrayJSON(body []byte) (*Result, error) {
	var configs []json.RawMessage
	if body[0] == '[' {
		if err := json.Unmarshal(body, &configs); err != nil {
			return nil, fmt.Errorf("bad JSON: %w", err)
		}
	} else {
		var probe map[string]json.RawMessage
		if err := json.Unmarshal(body, &probe); err != nil {
			return nil, fmt.Errorf("bad JSON: %w", err)
		}
		if _, ok := probe["outbounds"]; !ok {
			if _, sb := probe["route"]; sb {
				return nil, errors.New("got a sing-box config; set a User-Agent the panel answers with Xray JSON")
			}
			return nil, errors.New("JSON has no outbounds; not an Xray config")
		}
		configs = []json.RawMessage{body}
	}
	res := &Result{}
	for i, raw := range configs {
		s, err := ServerFromConfig(raw)
		if err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("config #%d: %v", i+1, err))
			continue
		}
		res.Servers = append(res.Servers, *s)
	}
	if len(res.Servers) == 0 {
		if len(res.Errors) > 0 {
			return nil, errors.New(res.Errors[0])
		}
		return nil, errors.New("no configs found")
	}
	return res, nil
}

// ServerFromConfig makes a server from one complete Xray config and fills the
// display fields from its main proxy outbound.
func ServerFromConfig(raw json.RawMessage) (*store.Server, error) {
	var cfg struct {
		Remarks   string           `json:"remarks"`
		Outbounds []map[string]any `json:"outbounds"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, err
	}
	if len(cfg.Outbounds) == 0 {
		return nil, errors.New("no outbounds")
	}
	s := &store.Server{ID: store.NewID(), Kind: store.KindJSON, Config: compact(raw), Name: cfg.Remarks}
	proxies := 0
	for _, ob := range cfg.Outbounds {
		proto, _ := ob["protocol"].(string)
		switch proto {
		case "freedom", "direct", "blackhole", "block", "dns", "loopback", "":
			continue
		}
		proxies++
		if s.Protocol != "" {
			continue
		}
		Describe(s, ob)
	}
	if proxies == 0 {
		return nil, errors.New("no proxy outbounds")
	}
	if proxies > 1 {
		s.Protocol = fmt.Sprintf("%s +%d", s.Protocol, proxies-1)
	}
	if s.Name == "" {
		s.Name = s.Address
	}
	return s, nil
}

// Describe fills the display fields of a server from its outbound.
func Describe(s *store.Server, ob map[string]any) {
	s.Protocol, _ = ob["protocol"].(string)
	s.Transport, s.Security, s.Address, s.Port = "", "", "", 0
	if st, ok := ob["settings"].(map[string]any); ok {
		s.Address, s.Port = addrOf(st)
	}
	if ss, ok := ob["streamSettings"].(map[string]any); ok {
		s.Transport, _ = ss["network"].(string)
		s.Security, _ = ss["security"].(string)
	}
	if s.Transport == "" {
		s.Transport = "raw"
	}
}

func addrOf(st map[string]any) (string, int) {
	num := func(v any) int {
		f, _ := v.(float64)
		return int(f)
	}
	if a, ok := st["address"].(string); ok {
		return a, num(st["port"])
	}
	for _, key := range []string{"vnext", "servers"} {
		if list, ok := st[key].([]any); ok && len(list) > 0 {
			if m, ok := list[0].(map[string]any); ok {
				a, _ := m["address"].(string)
				return a, num(m["port"])
			}
		}
	}
	if peers, ok := st["peers"].([]any); ok && len(peers) > 0 {
		if m, ok := peers[0].(map[string]any); ok {
			ep, _ := m["endpoint"].(string)
			return ep, 0
		}
	}
	return "", 0
}

func parseMeta(h http.Header) Meta {
	var m Meta
	for _, part := range strings.Split(h.Get("subscription-userinfo"), ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		switch strings.TrimSpace(k) {
		case "upload":
			m.Upload = n
		case "download":
			m.Download = n
		case "total":
			m.Total = n
		case "expire":
			m.Expire = n
		}
	}
	m.Title = decodeMaybeB64(h.Get("profile-title"))
	m.Announce = decodeMaybeB64(h.Get("announce"))
	m.SupportURL = h.Get("support-url")
	m.WebPageURL = h.Get("profile-web-page-url")
	if n, err := strconv.Atoi(strings.TrimSpace(h.Get("profile-update-interval"))); err == nil {
		m.UpdateIntervalHours = n
	}
	return m
}

func decodeMaybeB64(v string) string {
	if rest, ok := strings.CutPrefix(v, "base64:"); ok {
		if b, err := links.DecodeB64(rest); err == nil {
			return string(b)
		}
	}
	return v
}

func containsLink(text string) bool {
	for _, line := range strings.Split(text, "\n") {
		if links.IsLink(line) {
			return true
		}
	}
	return false
}

func compact(raw json.RawMessage) json.RawMessage {
	var buf bytes.Buffer
	if json.Compact(&buf, raw) != nil {
		return raw
	}
	return buf.Bytes()
}

func short(s string) string {
	if len(s) > 40 {
		return s[:40] + "…"
	}
	return s
}

func NewClient() *http.Client {
	return &http.Client{Timeout: 30 * time.Second}
}
