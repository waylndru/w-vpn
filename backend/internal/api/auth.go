package api

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	cookieName = "wvpn_session"
	sessionTTL = 30 * 24 * time.Hour
)

func HashPassword(pw string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(h), err
}

func checkPassword(hash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

// Session tokens: user|expiry|hmac. The secret changes with the password, so
// changing it signs every browser out.
func sign(secret, user string, exp int64) string {
	m := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(m, "%s|%d", user, exp)
	return hex.EncodeToString(m.Sum(nil))
}

func makeToken(secret, user string) (string, time.Time) {
	exp := time.Now().Add(sessionTTL)
	raw := fmt.Sprintf("%s|%d|%s", user, exp.Unix(), sign(secret, user, exp.Unix()))
	return base64.RawURLEncoding.EncodeToString([]byte(raw)), exp
}

func checkToken(secret, user, token string) bool {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return false
	}
	// cut the known name off first: it may hold a "|" itself
	rest, ok := strings.CutPrefix(string(raw), user+"|")
	expS, mac, ok2 := strings.Cut(rest, "|")
	if !ok || !ok2 {
		return false
	}
	exp, err := strconv.ParseInt(expS, 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return false
	}
	return hmac.Equal([]byte(mac), []byte(sign(secret, user, exp)))
}

func (s *Server) authed(r *http.Request) bool {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return false
	}
	st := s.store.Get()
	return checkToken(st.Auth.Secret, st.Auth.Username, c.Value)
}

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.authed(r) {
			writeErr(w, http.StatusUnauthorized, "login required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func setSession(w http.ResponseWriter, secret, user string) {
	tok, exp := makeToken(secret, user)
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: tok, Path: "/", Expires: exp,
		HttpOnly: true, SameSite: http.SameSiteStrictMode})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	st := s.store.Get()
	if req.Username != st.Auth.Username || !checkPassword(st.Auth.PasswordHash, req.Password) {
		time.Sleep(700 * time.Millisecond)
		writeErr(w, http.StatusUnauthorized, "wrong username or password")
		return
	}
	setSession(w, st.Auth.Secret, st.Auth.Username)
	writeJSON(w, map[string]any{"ok": true})
}

// enterKey opens the web UI once, within half a minute of being made.
type enterKey struct {
	mu   sync.Mutex
	key  string
	till time.Time
}

func (e *enterKey) newKey() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.key, e.till = hex.EncodeToString(b), time.Now().Add(30*time.Second)
	return e.key
}

func (e *enterKey) use(key string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	ok := e.key != "" && hmac.Equal([]byte(key), []byte(e.key)) && time.Now().Before(e.till)
	if ok {
		e.key = ""
	}
	return ok
}

func (s *Server) handleEnter(w http.ResponseWriter, r *http.Request) {
	if s.enter.use(r.URL.Query().Get("key")) {
		st := s.store.Get()
		setSession(w, st.Auth.Secret, st.Auth.Username)
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1})
	writeJSON(w, map[string]any{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	st := s.store.Get()
	ok := s.authed(r)
	resp := map[string]any{"authenticated": ok, "version": s.Version}
	if ok {
		resp["username"] = st.Auth.Username
	}
	writeJSON(w, resp)
}
