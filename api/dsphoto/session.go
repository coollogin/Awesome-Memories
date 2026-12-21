package dsphoto

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/utils"
	"gorm.io/gorm"
)

const (
	sessionTTLDefault  = 14 * 24 * time.Hour
	sessionTTLRemember = 30 * 24 * time.Hour
	loginWindow        = 15 * time.Minute
	pairFailureLimit   = 10
	ipFailureLimit     = 100
	limiterMaxKeys     = 10000
)

func sessionTTL(remember bool) time.Duration {
	if remember {
		return sessionTTLRemember
	}
	return sessionTTLDefault
}

func hashSID(sid string) string {
	sum := sha256.Sum256([]byte(sid))
	return hex.EncodeToString(sum[:])
}

func newSID() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (h *handler) createSession(user *models.User, remember bool) (string, time.Time, error) {
	now := h.now()
	if err := h.db.Where("expires_at < ?", now).Delete(&models.DSPhotoSession{}).Error; err != nil {
		return "", time.Time{}, err
	}
	sid, err := newSID()
	if err != nil {
		return "", time.Time{}, err
	}
	expiresAt := now.Add(sessionTTL(remember))
	sess := models.DSPhotoSession{
		UserID:     user.ID,
		TokenHash:  hashSID(sid),
		ExpiresAt:  expiresAt,
		RememberMe: remember,
	}
	if err := h.db.Create(&sess).Error; err != nil {
		return "", time.Time{}, err
	}
	return sid, expiresAt, nil
}

func (h *handler) lookupSession(sid string) (*models.User, *models.DSPhotoSession, error) {
	if strings.TrimSpace(sid) == "" {
		return nil, nil, nil
	}
	var sess models.DSPhotoSession
	if err := h.db.Where("token_hash = ?", hashSID(sid)).First(&sess).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	if !sess.ExpiresAt.After(h.now()) {
		if err := h.db.Delete(&sess).Error; err != nil {
			return nil, nil, err
		}
		return nil, nil, nil
	}
	var user models.User
	if err := h.db.First(&user, sess.UserID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if err := h.db.Delete(&sess).Error; err != nil {
				return nil, nil, err
			}
			return nil, nil, nil
		}
		return nil, nil, err
	}
	return &user, &sess, nil
}

func (h *handler) deleteSession(sid string) error {
	if strings.TrimSpace(sid) == "" {
		return nil
	}
	return h.db.Where("token_hash = ?", hashSID(sid)).Delete(&models.DSPhotoSession{}).Error
}

func (h *handler) sidFromRequest(r *http.Request, p params) string {
	if c, err := r.Cookie("PHPSESSID"); err == nil && c.Value != "" {
		return c.Value
	}
	if v := p.query.Get("PHPSESSID"); v != "" {
		return v
	}
	if v := p.form.Get("PHPSESSID"); v != "" {
		return v
	}
	return r.Header.Get("X-SYNO-TOKEN")
}

func secureRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	endpoint := utils.ApiEndpointUrl()
	return endpoint != nil && endpoint.IsAbs() && strings.EqualFold(endpoint.Scheme, "https")
}

func (h *handler) setSessionCookie(w http.ResponseWriter, r *http.Request, sid string, maxAge int) {
	c := &http.Cookie{
		Name:     "PHPSESSID",
		Value:    sid,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secureRequest(r),
	}
	if maxAge <= 0 {
		c.MaxAge = -1
		c.Expires = time.Unix(0, 0)
	} else {
		c.MaxAge = maxAge
		c.Expires = h.now().Add(time.Duration(maxAge) * time.Second)
	}
	http.SetCookie(w, c)
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

type loginLimiter struct {
	mu   sync.Mutex
	now  func() time.Time
	pair map[string][]time.Time
	ip   map[string][]time.Time
}

func newLoginLimiter(now func() time.Time) *loginLimiter {
	if now == nil {
		now = time.Now
	}
	return &loginLimiter{
		now:  now,
		pair: make(map[string][]time.Time),
		ip:   make(map[string][]time.Time),
	}
}

func pairKey(ip, username string) string {
	return ip + "\x00" + username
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

func pruneLimiterMap(m map[string][]time.Time, cutoff time.Time) {
	for k, ts := range m {
		ts = pruneTimes(ts, cutoff)
		if len(ts) == 0 {
			delete(m, k)
		} else {
			m[k] = ts
		}
	}
	if len(m) <= limiterMaxKeys {
		return
	}
	type entry struct {
		key  string
		last time.Time
	}
	entries := make([]entry, 0, len(m))
	for k, ts := range m {
		entries = append(entries, entry{key: k, last: ts[len(ts)-1]})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].last.Before(entries[j].last) })
	for i := 0; i < len(entries)-limiterMaxKeys; i++ {
		delete(m, entries[i].key)
	}
}

func (l *loginLimiter) cleanupLocked(cutoff time.Time) {
	pruneLimiterMap(l.pair, cutoff)
	pruneLimiterMap(l.ip, cutoff)
}

func (l *loginLimiter) Allow(ip, username string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.cleanupLocked(now.Add(-loginWindow))
	return len(l.pair[pairKey(ip, username)]) < pairFailureLimit && len(l.ip[ip]) < ipFailureLimit
}

func (l *loginLimiter) Fail(ip, username string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.cleanupLocked(now.Add(-loginWindow))
	pk := pairKey(ip, username)
	l.pair[pk] = append(l.pair[pk], now)
	l.ip[ip] = append(l.ip[ip], now)
}

func (l *loginLimiter) Succeed(ip, username string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.cleanupLocked(now.Add(-loginWindow))
	delete(l.pair, pairKey(ip, username))
}
