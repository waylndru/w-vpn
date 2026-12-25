// Package links turns share links (vless://, vmess://, trojan://, ss://,
// hysteria2:// / hy2://, socks://) into Xray outbound objects, following the
// share-link conventions of v2rayN, Happ and the XTLS standard proposal.
package links

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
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

// parseURL also returns the name after "#". It is taken off first: net/url
// refuses the whole link for a "%" there that encodes nothing ("50% off").
func parseURL(link string) (u *url.URL, name string, err error) {
	link, name, _ = strings.Cut(link, "#")
	if u, err = url.Parse(link); err != nil {
		return nil, "", err
	}
	if name = decodeName(name); name == "" {
		name = u.Hostname()
	}
	return u, name, nil
}

func decodeName(s string) string {
	var b strings.Builder
	for i := range len(s) {
		b.WriteByte(s[i])
		if s[i] != '%' {
			continue
		}
		if i+2 < len(s) {
			if _, err := hex.DecodeString(s[i+1 : i+3]); err == nil {
				continue
			}
		}
		b.WriteString("25") // a plain percent sign
	}
	s, _ = url.PathUnescape(b.String())
	return strings.TrimSpace(s)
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
	kcpMask                       bool // see kcpMasks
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
		kcpMask:     q.Has("headerType") || q.Has("headertype") || q.Has("seed"),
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
	if udp, _ := fm["udp"].([]any); network == "kcp" && len(udp) == 0 {
		masks, err := kcpMasks(p)
		if err != nil {
			return nil, "", err
		}
		if len(masks) > 0 {
			if fm == nil {
				fm = map[string]any{}
			}
			fm["udp"] = masks
		}
	}
	if fm != nil {
		ss["finalmask"] = fm
	}
	return ss, network, nil
}

// kcpHeaders are the header types of links by their names in Xray.
var kcpHeaders = map[string]string{
	"srtp": "srtp", "utp": "utp", "wechat-video": "wechat", "dtls": "dtls", "wireguard": "wireguard", "dns": "dns",
}

// kcpMasks is what mKCP's "header" and "seed" became in Xray 26.1.31: the
// encryption with the seed, or a simple scrambling without one, and the header
// around it (the last mask is the outermost).
// The scrambling was always on before, and is off by default since. A link
// tells which it is by naming the header or the seed, even as "none" or empty:
// panels did so while servers had them. Today's put masks in "fm", and with
// none on the server name nothing (streamParams.kcpMask).
func kcpMasks(p streamParams) ([]any, error) {
	if !p.kcpMask {
		return nil, nil
	}
	mask := map[string]any{"type": "mkcp-legacy"}
	if p.seed != "" {
		mask["settings"] = map[string]any{"value": p.seed}
	}
	masks := []any{mask}
	if p.headerType != "" && p.headerType != "none" {
		h := kcpHeaders[p.headerType]
		if h == "" {
			return nil, fmt.Errorf("unsupported mKCP header %q", p.headerType)
		}
		masks = append(masks, map[string]any{"type": "mkcp-legacy", "settings": map[string]any{"header": h}})
	}
	return masks, nil
}

// ------------------------------------------------------------ protocols

func parseVLESSTrojan(link, proto string) (*Parsed, error) {
	u, name, err := parseURL(link)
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
		// Vision needs TLS or REALITY with no transport in between, which raw
		// and mKCP give, or VLESS's own encryption, over any transport
		bare := network == "raw" || network == "kcp" && sp.security == "tls"
		if flow := q.Get("flow"); flow != "" && (bare || enc != "none") {
			settings["flow"] = flow
		}
	} else {
		settings["password"] = secret
	}
	return &Parsed{
		Name:      name,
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
		pbk: str("pbk"), sid: str("sid"), spx: str("spx"), finalmask: str("fm"),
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
	if sp.network == "kcp" || sp.network == "mkcp" {
		sp.seed = str("path")
		// "type" is always there. With no seed today's panels leave the path
		// out and write the MTU, older ones and v2rayN never write that.
		_, path := v["path"]
		_, mtu := v["mtu"]
		_, tti := v["tti"]
		sp.kcpMask = path || !mtu && !tti || sp.headerType != "" && sp.headerType != "none"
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
		name = decodeName(rest[i+1:])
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
	q, _ := url.ParseQuery(query)
	if q.Get("plugin") != "" {
		return nil, errors.New("ss: SIP003 plugins are not supported by Xray")
	}
	// not in the standard, but panels write a transport and TLS as for VLESS
	stream, network, err := buildStream(streamFromQuery(q, "none"))
	if err != nil {
		return nil, fmt.Errorf("ss: %w", err)
	}
	if name == "" {
		name = host
	}
	ob := map[string]any{"protocol": "shadowsocks",
		"settings": map[string]any{"address": host, "port": port, "method": method, "password": password}}
	security := stream["security"].(string)
	if len(stream) > 2 || network != "raw" || security != "none" { // more than plain TCP
		ob["streamSettings"] = stream
	}
	return &Parsed{
		Name: name, Outbound: ob,
		Protocol: "shadowsocks", Transport: network, Security: security, Address: host, Port: port,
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
	u, name, err := parseURL(link)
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
		Name: name,
		Outbound: map[string]any{"protocol": "hysteria",
			"settings":       map[string]any{"version": 2, "address": host, "port": port},
			"streamSettings": stream},
		Protocol: "hysteria2", Transport: "hysteria", Security: "tls", Address: host, Port: port,
	}, nil
}

func parseSocks(link string) (*Parsed, error) {
	u, name, err := parseURL(link)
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
		// base64 of user:pass; a plain name can look like base64 too
		if b, err := decodeB64(user); err == nil && utf8.Valid(b) && strings.Contains(string(b), ":") {
			user, pass, _ = strings.Cut(string(b), ":")
		}
	}
	if user != "" {
		settings["user"] = user
		settings["pass"] = pass
	}
	return &Parsed{
		Name:     name,
		Outbound: map[string]any{"protocol": "socks", "settings": settings},
		Protocol: "socks", Transport: "raw", Security: "none", Address: host, Port: port,
	}, nil
}
