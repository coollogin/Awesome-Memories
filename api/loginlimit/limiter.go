package loginlimit

import (
	"sort"
	"sync"
	"time"
)

const (
	failureWindow     = 15 * time.Minute
	pairFailureLimit  = 5
	pairBlockDuration = time.Hour
	ipFailureLimit    = 15
	ipBlockDuration   = 24 * time.Hour
	maxTrackedKeys    = 10000
)

type Limiter struct {
	mu               sync.Mutex
	now              func() time.Time
	pairFailures     map[string][]time.Time
	ipFailures       map[string][]time.Time
	pairBlockedUntil map[string]time.Time
	ipBlockedUntil   map[string]time.Time
}

func NewLimiter(now func() time.Time) *Limiter {
	if now == nil {
		now = time.Now
	}
	return &Limiter{
		now:              now,
		pairFailures:     make(map[string][]time.Time),
		ipFailures:       make(map[string][]time.Time),
		pairBlockedUntil: make(map[string]time.Time),
		ipBlockedUntil:   make(map[string]time.Time),
	}
}

func pairKey(ip, username string) string {
	return ip + "\x00" + username
}

func (l *Limiter) RetryAfter(ip, username string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	l.cleanupLocked(now)
	return l.retryAfterLocked(ip, username, now)
}

func (l *Limiter) Fail(ip, username string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	l.cleanupLocked(now)

	key := pairKey(ip, username)
	l.pairFailures[key] = append(l.pairFailures[key], now)
	l.ipFailures[ip] = append(l.ipFailures[ip], now)

	if len(l.pairFailures[key]) >= pairFailureLimit {
		l.pairBlockedUntil[key] = now.Add(pairBlockDuration)
		delete(l.pairFailures, key)
	}
	if len(l.ipFailures[ip]) >= ipFailureLimit {
		l.ipBlockedUntil[ip] = now.Add(ipBlockDuration)
		delete(l.ipFailures, ip)
	}

	l.trimLocked()
	return l.retryAfterLocked(ip, username, now)
}

func (l *Limiter) Succeed(ip, username string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.cleanupLocked(l.now())
	key := pairKey(ip, username)
	delete(l.pairFailures, key)
	delete(l.pairBlockedUntil, key)
}

func (l *Limiter) retryAfterLocked(ip, username string, now time.Time) time.Duration {
	key := pairKey(ip, username)
	pairRemaining := blockRemaining(l.pairBlockedUntil, key, now)
	ipRemaining := blockRemaining(l.ipBlockedUntil, ip, now)
	if ipRemaining > pairRemaining {
		return ipRemaining
	}
	return pairRemaining
}

func (l *Limiter) cleanupLocked(now time.Time) {
	cutoff := now.Add(-failureWindow)
	pruneFailureMap(l.pairFailures, cutoff)
	pruneFailureMap(l.ipFailures, cutoff)
	pruneBlockMap(l.pairBlockedUntil, now)
	pruneBlockMap(l.ipBlockedUntil, now)
	l.trimLocked()
}

func (l *Limiter) trimLocked() {
	trimFailureMap(l.pairFailures)
	trimFailureMap(l.ipFailures)
	trimBlockMap(l.pairBlockedUntil)
	trimBlockMap(l.ipBlockedUntil)
}

func blockRemaining(blocks map[string]time.Time, key string, now time.Time) time.Duration {
	until, ok := blocks[key]
	if !ok {
		return 0
	}
	if !until.After(now) {
		delete(blocks, key)
		return 0
	}
	return until.Sub(now)
}

func pruneTimes(times []time.Time, cutoff time.Time) []time.Time {
	kept := times[:0]
	for _, ts := range times {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	return kept
}

func pruneFailureMap(m map[string][]time.Time, cutoff time.Time) {
	for key, times := range m {
		times = pruneTimes(times, cutoff)
		if len(times) == 0 {
			delete(m, key)
		} else {
			m[key] = times
		}
	}
}

func pruneBlockMap(m map[string]time.Time, now time.Time) {
	for key, until := range m {
		if !until.After(now) {
			delete(m, key)
		}
	}
}

func trimFailureMap(m map[string][]time.Time) {
	if len(m) <= maxTrackedKeys {
		return
	}
	type entry struct {
		key  string
		last time.Time
	}
	entries := make([]entry, 0, len(m))
	for key, times := range m {
		entries = append(entries, entry{key: key, last: times[len(times)-1]})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].last.Before(entries[j].last) })
	for i := 0; i < len(entries)-maxTrackedKeys; i++ {
		delete(m, entries[i].key)
	}
}

func trimBlockMap(m map[string]time.Time) {
	if len(m) <= maxTrackedKeys {
		return
	}
	type entry struct {
		key   string
		until time.Time
	}
	entries := make([]entry, 0, len(m))
	for key, until := range m {
		entries = append(entries, entry{key: key, until: until})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].until.Before(entries[j].until) })
	for i := 0; i < len(entries)-maxTrackedKeys; i++ {
		delete(m, entries[i].key)
	}
}
