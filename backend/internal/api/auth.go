package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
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
	parts := strings.Split(string(raw), "|")
	if len(parts) != 3 || parts[0] != user {
		return false
	}
	exp, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return false
	}
	return hmac.Equal([]byte(parts[2]), []byte(sign(secret, user, exp)))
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
