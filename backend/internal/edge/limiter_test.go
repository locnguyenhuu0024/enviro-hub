package edge

import (
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestLimiterSlidingWindowAndLock(t *testing.T) {
	limiter := NewLimiter()
	start := time.Unix(0, 0)
	ip := netip.MustParseAddr("192.0.2.1")
	for i := 0; i < 9; i++ {
		limiter.Attempt(ip, false, start)
	}
	later := start.Add(9 * time.Minute)
	if retry := limiter.Attempt(ip, true, later); retry != 0 {
		t.Fatalf("success before lock: %v", retry)
	}
	if retry := limiter.Attempt(ip, false, later); retry != 0 {
		t.Fatalf("tenth failure: %v", retry)
	}
	if retry := limiter.Attempt(ip, true, later); retry != 15*time.Minute {
		t.Fatalf("success during lock: %v", retry)
	}
	if retry := limiter.Attempt(ip, true, later.Add(15*time.Minute)); retry != 0 {
		t.Fatalf("expired lock: %v", retry)
	}

	other := netip.MustParseAddr("192.0.2.2")
	for i := 0; i < 9; i++ {
		limiter.Attempt(other, false, start)
	}
	limiter.Attempt(other, false, start.Add(10*time.Minute))
	if retry := limiter.Retry(other, start.Add(10*time.Minute)); retry != 0 {
		t.Fatalf("expired failures counted: %v", retry)
	}
}

func TestTrustedProxyAddressesAndScheme(t *testing.T) {
	r := httptest.NewRequest("GET", "http://example.com/api/v1/stream", nil)
	r.RemoteAddr = "192.0.2.3:8080"
	r.Header.Set("CF-Connecting-IP", "203.0.113.4")
	r.Header.Set("X-Forwarded-Proto", "https")
	var proxy Proxy
	if proxy.ClientIP(r).String() != "192.0.2.3" || proxy.SameOrigin(r, "https://example.com") {
		t.Fatal("untrusted metadata honored")
	}
	proxy.Trusted = []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}
	if proxy.ClientIP(r).String() != "203.0.113.4" || !proxy.SameOrigin(r, "https://example.com") {
		t.Fatal("trusted metadata ignored")
	}
	r.Header.Add("CF-Connecting-IP", "203.0.113.5")
	if proxy.ClientIP(r).String() != "192.0.2.3" {
		t.Fatal("ambiguous forwarding header accepted")
	}
}
