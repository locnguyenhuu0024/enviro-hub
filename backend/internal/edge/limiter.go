package edge

import (
	"container/list"
	"net/netip"
	"sync"
	"time"
)

const (
	failureLimit    = 10
	window          = 10 * time.Minute
	lockTime        = 15 * time.Minute
	limiterCapacity = 4096
)

type attempts struct {
	ip          netip.Addr
	failures    [failureLimit]time.Time
	count       int
	lockedUntil time.Time
}

// Limiter keeps only the most recently used failure entries.
type Limiter struct {
	mu      sync.Mutex
	clients map[netip.Addr]*list.Element
	recent  list.List
}

func NewLimiter() *Limiter { return &Limiter{clients: make(map[netip.Addr]*list.Element)} }

func (l *Limiter) Retry(ip netip.Addr, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	if entry := l.clients[ip]; entry != nil {
		return max(0, entry.Value.(*attempts).lockedUntil.Sub(now))
	}
	return 0
}

// Attempt counts invalid credentials atomically with the lock check. The
// attempt that locks the client still receives the ordinary auth failure.
func (l *Limiter) Attempt(ip netip.Addr, valid bool, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	entry := l.clients[ip]
	if entry != nil {
		if retry := entry.Value.(*attempts).lockedUntil.Sub(now); retry > 0 {
			return retry
		}
	}
	if valid {
		return 0
	}
	if entry == nil {
		if len(l.clients) == limiterCapacity {
			oldest := l.recent.Back()
			delete(l.clients, oldest.Value.(*attempts).ip)
			l.recent.Remove(oldest)
		}
		entry = l.recent.PushFront(&attempts{ip: ip})
		l.clients[ip] = entry
	}
	l.recent.MoveToFront(entry)
	a := entry.Value.(*attempts)
	first := 0
	for first < a.count && !a.failures[first].After(now.Add(-window)) {
		first++
	}
	a.count = copy(a.failures[:], a.failures[first:a.count])
	a.failures[a.count] = now
	a.count++
	if a.count == failureLimit {
		a.lockedUntil = now.Add(lockTime)
		a.count = 0
	}
	return 0
}
