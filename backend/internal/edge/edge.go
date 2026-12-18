package edge

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

type Proxy struct{ Trusted []netip.Prefix }

func peer(r *http.Request) netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	addr, _ := netip.ParseAddr(host)
	return addr.Unmap()
}

func (p Proxy) trusted(addr netip.Addr) bool {
	for _, prefix := range p.Trusted {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

func (p Proxy) ClientIP(r *http.Request) netip.Addr {
	addr := peer(r)
	if p.trusted(addr) && len(r.Header.Values("CF-Connecting-IP")) == 1 {
		if forwarded, err := netip.ParseAddr(r.Header.Get("CF-Connecting-IP")); err == nil && forwarded.Zone() == "" {
			return forwarded.Unmap()
		}
	}
	return addr
}

func (p Proxy) SameOrigin(r *http.Request, origin string) bool {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if p.trusted(peer(r)) && len(r.Header.Values("X-Forwarded-Proto")) == 1 {
		if value := r.Header.Get("X-Forwarded-Proto"); value == "https" || value == "http" {
			scheme = value
		}
	}
	return origin == scheme+"://"+r.Host
}

type Origins map[string]struct{}

func (o Origins) Allows(origin string) bool {
	_, ok := o[origin]
	return origin != "" && ok
}

func (o Origins) CORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(r.Header.Values("Origin")) == 1 && o.Allows(r.Header.Get("Origin")) {
			w.Header().Add("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Origin", r.Header.Get("Origin"))
			if r.Method == http.MethodOptions {
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				w.Header().Set("Access-Control-Max-Age", "600")
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

type Token struct {
	digest  [sha256.Size]byte
	enabled bool
}

func NewToken(token string) Token { return Token{sha256.Sum256([]byte(token)), token != ""} }

func (t Token) Matches(supplied string) bool {
	digest := sha256.Sum256([]byte(supplied))
	return subtle.ConstantTimeCompare(digest[:], t.digest[:]) == 1 && t.enabled
}

func (t Token) MatchesBearer(header string) bool {
	scheme, supplied, ok := strings.Cut(header, " ")
	return t.Matches(supplied) && ok && strings.EqualFold(scheme, "Bearer")
}

func RateLimited(w http.ResponseWriter, retry time.Duration) {
	seconds := (retry + time.Second - 1) / time.Second
	w.Header().Set("Retry-After", strconv.FormatInt(int64(seconds), 10))
	Problem(w, http.StatusTooManyRequests, "Too many failed authentication attempts")
}

func Problem(w http.ResponseWriter, code int, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type": "about:blank", "title": http.StatusText(code), "status": code, "detail": detail,
	})
}
