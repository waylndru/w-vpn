// Package links turns share links (vless://, vmess://, trojan://, ss://,
// hysteria2:// / hy2://, socks://) into Xray outbound objects, following the
// share-link conventions of v2rayN, Happ and the XTLS standard proposal.
package links

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

type Parsed struct {
	Name      string
	Outbound  map[string]any
	Protocol  string
	Transport string
	Security  string
	Address   string
	Port      int
}

var ErrUnsupported = errors.New("unsupported link")

// IsLink reports whether a line looks like a share link we can parse.
func IsLink(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, p := range []string{"vless://", "vmess://", "trojan://", "ss://", "hysteria2://", "hy2://", "socks://", "socks5://"} {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

func Parse(link string) (*Parsed, error) {
	link = strings.TrimSpace(link)
	scheme, _, ok := strings.Cut(link, "://")
	if !ok {
		return nil, ErrUnsupported
	}
	switch strings.ToLower(scheme) {
	case "vless":
		return parseVLESSTrojan(link, "vless")
	case "trojan":
		return parseVLESSTrojan(link, "trojan")
	case "vmess":
		return parseVMess(link)
	case "ss":
		return parseSS(link)
	case "hysteria2", "hy2":
		return parseHysteria2(link)
	case "socks", "socks5":
		return parseSocks(link)
	}
	return nil, fmt.Errorf("%w: %s", ErrUnsupported, scheme)
}

// ---------------------------------------------------------------- helpers

func decodeB64(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, "=")
	for _, enc := range []*base64.Encoding{base64.RawStdEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(s); err == nil {
			return b, nil
		}
	}
	return nil, errors.New("bad base64")
}

// DecodeB64 is exported for the subscription parser.
func DecodeB64(s string) ([]byte, error) { return decodeB64(s) }

func fragmentName(u *url.URL, fallback string) string {
	if u.Fragment != "" {
		return strings.TrimSpace(u.Fragment)
	}
	return fallback
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func hostPort(u *url.URL) (string, int, error) {
	host := u.Hostname()
	p, err := strconv.Atoi(u.Port())
	if host == "" || err != nil || p <= 0 || p > 65535 {
		return "", 0, fmt.Errorf("bad address %q", u.Host)
	}
	return host, p, nil
}

func first(q url.Values, keys ...string) string {
	for _, k := range keys {
		if v := q.Get(k); v != "" {
			return v
		}
	}
	return ""
}

// parseJSONParam accepts a JSON object given raw or base64-encoded.
func parseJSONParam(s string) (map[string]any, error) {
	if s == "" {
		return nil, nil
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err == nil {
		return m, nil
	}
	if b, err := decodeB64(s); err == nil {
		if err := json.Unmarshal(b, &m); err == nil {
			return m, nil
		}
	}
	return nil, fmt.Errorf("bad JSON parameter %q", s)
}

// ------------------------------------------------------- stream settings

type streamParams struct {
	network, security             string
	host, path, mode, serviceName string
	authority, headerType, seed   string
	multiMode                     bool
	sni, fp, alpn                 string
	pbk, sid, spx, pqv            string
	ech, pcs, vcn                 string
	extra, finalmask              string
}

func streamFromQuery(q url.Values, defSecurity string) streamParams {
	p := streamParams{
		network:     strings.ToLower(first(q, "type", "net", "network")),
		security:    strings.ToLower(first(q, "security")),
		host:        q.Get("host"),
		path:        q.Get("path"),
		mode:        q.Get("mode"),
		serviceName: first(q, "serviceName", "servicename"),
		authority:   q.Get("authority"),
		headerType:  first(q, "headerType", "headertype"),
		seed:        q.Get("seed"),
		sni:         first(q, "sni", "peer", "serverName"),
		fp:          first(q, "fp", "fingerprint"),
		alpn:        q.Get("alpn"),
		pbk:         first(q, "pbk", "publicKey", "password"),
		sid:         first(q, "sid", "shortId"),
		spx:         first(q, "spx", "spiderX"),
		pqv:         first(q, "pqv", "mldsa65Verify"),
		ech:         first(q, "ech", "echConfigList"),
		pcs:         first(q, "pcs", "pinnedPeerCertSha256"),
		vcn:         first(q, "vcn", "verifyPeerCertByName"),
		extra:       q.Get("extra"),
		finalmask:   first(q, "fm", "finalmask"),
	}
	if p.network == "" {
		p.network = "raw"
	}
	if p.security == "" {
		p.security = defSecurity
	}
	if p.security == "xtls" {
		p.security = "tls"
	}
	if p.network == "grpc" && (p.mode == "multi" || q.Get("multiMode") == "true") {
		p.multiMode = true
	}
	return p
}

func buildStream(p streamParams) (map[string]any, string, error) {
	ss := map[string]any{}
	network := p.network
	switch network {
	case "tcp", "raw":
		network = "raw"
		if p.headerType == "http" {
			req := map[string]any{}
			if p.path != "" {
				req["path"] = splitList(p.path)
			}
			if p.host != "" {
				req["headers"] = map[string]any{"Host": splitList(p.host)}
			}
			ss["rawSettings"] = map[string]any{"header": map[string]any{"type": "http", "request": req}}
		}
	case "ws", "websocket":
		network = "ws"
		ws := map[string]any{}
		if p.path != "" {
			ws["path"] = p.path
		}
		if p.host != "" {
			ws["host"] = p.host
		}
		ss["wsSettings"] = ws
	case "httpupgrade":
		hu := map[string]any{}
		if p.path != "" {
			hu["path"] = p.path
		}
		if p.host != "" {
			hu["host"] = p.host
		}
		ss["httpupgradeSettings"] = hu
	case "grpc", "gun":
		network = "grpc"
		g := map[string]any{"serviceName": p.serviceName}
		if p.authority != "" {
			g["authority"] = p.authority
		}
		if p.multiMode {
			g["multiMode"] = true
		}
		ss["grpcSettings"] = g
	case "xhttp", "splithttp":
		network = "xhttp"
		x := map[string]any{}
		if p.path != "" {
			x["path"] = p.path
		}
		if p.host != "" {
			x["host"] = p.host
		}
		if p.mode != "" {
			x["mode"] = p.mode
		}
		extra, err := parseJSONParam(p.extra)
		if err != nil {
			return nil, "", err
		}
		if extra != nil {
			x["extra"] = extra
		}
		ss["xhttpSettings"] = x
	case "kcp", "mkcp":
		network = "kcp"
		ss["kcpSettings"] = map[string]any{}
	case "hysteria":
	default:
		return nil, "", fmt.Errorf("unsupported transport %q", p.network)
	}
	ss["network"] = network

	switch p.security {
	case "", "none":
		ss["security"] = "none"
	case "tls":
		t := map[string]any{}
		if p.sni != "" {
			t["serverName"] = p.sni
		}
		if p.fp != "" {
			t["fingerprint"] = p.fp
		}
		if a := splitList(p.alpn); len(a) > 0 {
			t["alpn"] = a
		}
		if p.ech != "" {
			t["echConfigList"] = p.ech
		}
		if p.pcs != "" {
			t["pinnedPeerCertSha256"] = p.pcs
		}
		if p.vcn != "" {
			t["verifyPeerCertByName"] = p.vcn
		}
		ss["security"] = "tls"
		ss["tlsSettings"] = t
	case "reality":
		if p.pbk == "" {
			return nil, "", errors.New("reality link without pbk")
		}
		fp := p.fp
		if fp == "" {
			fp = "chrome"
		}
		r := map[string]any{"publicKey": p.pbk, "fingerprint": fp}
		if p.sni != "" {
			r["serverName"] = p.sni
		}
		if p.sid != "" {
			r["shortId"] = p.sid
		}
		if p.spx != "" {
			r["spiderX"] = p.spx
		}
		if p.pqv != "" {
			r["mldsa65Verify"] = p.pqv
		}
		ss["security"] = "reality"
		ss["realitySettings"] = r
	default:
		return nil, "", fmt.Errorf("unsupported security %q", p.security)
	}

	fm, err := parseJSONParam(p.finalmask)
	if err != nil {
		return nil, "", err
	}
	if fm != nil {
		ss["finalmask"] = fm
	}
	return ss, network, nil
}

// ------------------------------------------------------------ protocols

func parseVLESSTrojan(link, proto string) (*Parsed, error) {
	u, err := url.Parse(link)
	if err != nil {
		return nil, err
	}
	host, port, err := hostPort(u)
	if err != nil {
		return nil, err
	}
	secret := u.User.Username()
	if pw, ok := u.User.Password(); ok && proto == "trojan" {
		secret += ":" + pw // a colon in the password, not a user name
	}
	if secret == "" {
		return nil, errors.New("link without id/password")
	}
	q := u.Query()
	def := "none"
	if proto == "trojan" {
		def = "tls"
	}
	sp := streamFromQuery(q, def)
	stream, network, err := buildStream(sp)
	if err != nil {
		return nil, err
	}
	settings := map[string]any{"address": host, "port": port}
	if proto == "vless" {
		settings["id"] = secret
		enc := q.Get("encryption")
		if enc == "" {
			enc = "none"
		}
		settings["encryption"] = enc
		if flow := q.Get("flow"); flow != "" && network == "raw" {
			settings["flow"] = flow
		}
	} else {
		settings["password"] = secret
	}
	return &Parsed{
		Name:      fragmentName(u, host),
		Outbound:  map[string]any{"protocol": proto, "settings": settings, "streamSettings": stream},
		Protocol:  proto,
		Transport: network,
		Security:  stream["security"].(string),
		Address:   host,
		Port:      port,
	}, nil
}

func parseVMess(link string) (*Parsed, error) {
	body := strings.TrimPrefix(strings.TrimPrefix(link, "vmess://"), "VMESS://")
	raw, err := decodeB64(body)
	if err != nil {
		return nil, fmt.Errorf("vmess: %w", err)
	}
	var v map[string]any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, fmt.Errorf("vmess: %w", err)
	}
	str := func(k string) string {
		switch x := v[k].(type) {
		case string:
			return x
		case float64:
			return strconv.Itoa(int(x))
		}
		return ""
	}
	port, _ := strconv.Atoi(str("port"))
	host := str("add")
	if host == "" || port <= 0 {
		return nil, errors.New("vmess: bad address")
	}
	sec := str("tls")
	if sec == "" {
		sec = "none"
	}
	sp := streamParams{
		network: strings.ToLower(str("net")), security: sec,
		host: str("host"), path: str("path"), headerType: str("type"),
		sni: str("sni"), fp: str("fp"), alpn: str("alpn"),
		serviceName: str("path"), mode: str("mode"),
		pbk: str("pbk"), sid: str("sid"), spx: str("spx"),
	}
	if sp.network == "" {
		sp.network = "raw"
	}
	if sp.network == "grpc" && str("type") == "multi" {
		sp.multiMode = true
	}
	if sp.network == "xhttp" || sp.network == "splithttp" {
		sp.mode = str("type")
		sp.extra = str("extra")
	}
	stream, network, err := buildStream(sp)
	if err != nil {
		return nil, err
	}
	scy := str("scy")
	if scy == "" {
		scy = "auto"
	}
	name := str("ps")
	if name == "" {
		name = host
	}
	return &Parsed{
		Name: name,
		Outbound: map[string]any{"protocol": "vmess",
			"settings":       map[string]any{"address": host, "port": port, "id": str("id"), "security": scy},
			"streamSettings": stream},
		Protocol: "vmess", Transport: network, Security: stream["security"].(string),
		Address: host, Port: port,
	}, nil
}

func parseSS(link string) (*Parsed, error) {
	rest := link[len("ss://"):]
	name := ""
	if i := strings.Index(rest, "#"); i >= 0 {
		name, _ = url.PathUnescape(rest[i+1:])
		rest = rest[:i]
	}
	query := ""
	if i := strings.Index(rest, "?"); i >= 0 {
		query = rest[i+1:]
		rest = rest[:i]
	}
	rest = strings.TrimSuffix(rest, "/")
	var method, password, hostport string
	if at := strings.LastIndex(rest, "@"); at >= 0 {
		// SIP002: base64(method:password)@host:port, or plain for 2022 ciphers
		userinfo, _ := url.PathUnescape(rest[:at])
		hostport = rest[at+1:]
		if b, err := decodeB64(userinfo); err == nil && strings.Contains(string(b), ":") {
			userinfo = string(b)
		}
		method, password, _ = strings.Cut(userinfo, ":")
	} else {
		// legacy: base64(method:password@host:port)
		b, err := decodeB64(rest)
		if err != nil {
			return nil, fmt.Errorf("ss: %w", err)
		}
		s := string(b)
		at := strings.LastIndex(s, "@")
		if at < 0 {
			return nil, errors.New("ss: bad link")
		}
		method, password, _ = strings.Cut(s[:at], ":")
		hostport = s[at+1:]
	}
	host, portS, err := net.SplitHostPort(hostport)
	if err != nil {
		return nil, fmt.Errorf("ss: %w", err)
	}
	port, _ := strconv.Atoi(portS)
	if method == "" || password == "" || port <= 0 {
		return nil, errors.New("ss: bad link")
	}
	if q, _ := url.ParseQuery(query); q.Get("plugin") != "" {
		return nil, errors.New("ss: SIP003 plugins are not supported by Xray")
	}
	if name == "" {
		name = host
	}
	return &Parsed{
		Name: name,
		Outbound: map[string]any{"protocol": "shadowsocks",
			"settings": map[string]any{"address": host, "port": port, "method": method, "password": password}},
		Protocol: "shadowsocks", Transport: "raw", Security: "none", Address: host, Port: port,
	}, nil
}

var portsRe = regexp.MustCompile(`^([^/?#]*:)(\d+)([,-][\d,-]*)`)

// cutPorts takes the "443,20000-30000" of a multi-port link out, leaving its
// first port: net/url refuses anything but digits there.
func cutPorts(link string) (rest, ports string) {
	scheme, body, _ := strings.Cut(link, "://")
	at := 0 // after the password, which may hold anything
	if i := strings.IndexAny(body, "/?#"); i >= 0 {
		at = strings.LastIndex(body[:i], "@") + 1
	} else {
		at = strings.LastIndex(body, "@") + 1
	}
	m := portsRe.FindStringSubmatch(body[at:])
	if m == nil {
		return link, ""
	}
	return scheme + "://" + body[:at] + m[1] + m[2] + body[at+len(m[0]):], m[2] + m[3]
}

func parseHysteria2(link string) (*Parsed, error) {
	link, multiPort := cutPorts(link)
	u, err := url.Parse(link)
	if err != nil {
		return nil, err
	}
	host := u.Hostname()
	q := u.Query()
	hopPorts := q.Get("mport")
	if multiPort != "" {
		hopPorts = multiPort
	}
	port, _ := strconv.Atoi(u.Port())
	if port == 0 {
		port = 443
	}
	auth := u.User.Username()
	if pw, ok := u.User.Password(); ok {
		auth += ":" + pw
	}
	tls := map[string]any{"alpn": []string{"h3"}}
	if sni := first(q, "sni", "peer"); sni != "" {
		tls["serverName"] = sni
	}
	if a := splitList(q.Get("alpn")); len(a) > 0 {
		tls["alpn"] = a
	}
	if pin := first(q, "pinSHA256", "pcs"); pin != "" {
		tls["pinnedPeerCertSha256"] = pin
	}
	stream := map[string]any{
		"network":          "hysteria",
		"security":         "tls",
		"tlsSettings":      tls,
		"hysteriaSettings": map[string]any{"version": 2, "auth": auth},
	}
	var udpMasks []any
	if q.Get("obfs") == "salamander" {
		udpMasks = append(udpMasks, map[string]any{"type": "salamander",
			"settings": map[string]any{"password": q.Get("obfs-password")}})
	}
	if hopPorts != "" {
		// Hysteria 2 port hopping: change the server port every interval.
		hop := map[string]any{"mode": "intervalRemote", "remotePorts": hopPorts}
		if iv, err := strconv.Atoi(strings.TrimSuffix(first(q, "mportHopInt", "hopInterval"), "s")); err == nil && iv >= 5 {
			hop["interval"] = iv
		}
		udpMasks = append(udpMasks, map[string]any{"type": "udphop", "settings": hop})
	}
	if fm, err := parseJSONParam(first(q, "fm", "finalmask")); err != nil {
		return nil, err
	} else if fm != nil {
		stream["finalmask"] = fm
	} else if len(udpMasks) > 0 {
		stream["finalmask"] = map[string]any{"udp": udpMasks}
	}
	return &Parsed{
		Name: fragmentName(u, host),
		Outbound: map[string]any{"protocol": "hysteria",
			"settings":       map[string]any{"version": 2, "address": host, "port": port},
			"streamSettings": stream},
		Protocol: "hysteria2", Transport: "hysteria", Security: "tls", Address: host, Port: port,
	}, nil
}

func parseSocks(link string) (*Parsed, error) {
	u, err := url.Parse(link)
	if err != nil {
		return nil, err
	}
	host, port, err := hostPort(u)
	if err != nil {
		return nil, err
	}
	settings := map[string]any{"address": host, "port": port}
	user := u.User.Username()
	pass, hasPass := u.User.Password()
	if user != "" && !hasPass {
		if b, err := decodeB64(user); err == nil {
			user, pass, _ = strings.Cut(string(b), ":")
		}
	}
	if user != "" {
		settings["user"] = user
		settings["pass"] = pass
	}
	return &Parsed{
		Name:     fragmentName(u, host),
		Outbound: map[string]any{"protocol": "socks", "settings": settings},
		Protocol: "socks", Transport: "raw", Security: "none", Address: host, Port: port,
	}, nil
}
