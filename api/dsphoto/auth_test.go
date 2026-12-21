package dsphoto

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/stretchr/testify/require"
)

func TestAuthLoginCheckauthLogout(t *testing.T) {
	h, db := testHandler(t)
	createTestUser(t, db, "alice", "secret", false)
	createTestUser(t, db, "admin", "adminpw", true)

	rec := doRequest(t, h, http.MethodPost, "/auth.php", url.Values{
		"api": {"SYNO.PhotoStation.Auth"}, "method": {"login"}, "version": {"1"},
		"username": {"alice"}, "password": {"secret"}, "remember_me": {"1"},
	})
	require.Equal(t, 200, rec.Code)
	cookie := requireCookie(t, rec, "PHPSESSID")
	require.True(t, cookie.HttpOnly)
	require.Equal(t, "/", cookie.Path)
	require.Equal(t, http.SameSiteLaxMode, cookie.SameSite)
	require.Equal(t, 30*24*3600, cookie.MaxAge)
	data := successData(t, rec).(map[string]any)
	sid := data["sid"].(string)
	require.Len(t, sid, 64)
	require.Equal(t, "alice", data["username"])
	require.Equal(t, false, data["reg_syno_user"])
	require.Equal(t, false, data["is_admin"])
	require.Equal(t, map[string]any{"browse": true, "upload": false, "manage": false}, data["permission"])
	require.Equal(t, true, data["allow_download"])

	var stored models.DSPhotoSession
	require.NoError(t, db.First(&stored).Error)
	require.Equal(t, hashSID(sid), stored.TokenHash)
	require.NotEqual(t, sid, stored.TokenHash)

	// checkauth: cookie, query, form, X-SYNO-TOKEN
	require.Equal(t, "alice", successData(t, doRequestWithCookie(t, h, "/auth.php?api=SYNO.PhotoStation.Auth&method=checkauth&version=1", cookie)).(map[string]any)["username"])
	require.Equal(t, "alice", successData(t, doRequest(t, h, http.MethodGet, "/auth.php?api=SYNO.PhotoStation.Auth&method=checkauth&version=1&PHPSESSID="+sid, nil)).(map[string]any)["username"])
	require.Equal(t, "alice", successData(t, doRequest(t, h, http.MethodPost, "/auth.php", url.Values{
		"api": {"SYNO.PhotoStation.Auth"}, "method": {"checkauth"}, "version": {"1"}, "PHPSESSID": {sid},
	})).(map[string]any)["username"])
	hdrReq := httptest.NewRequest(http.MethodGet, "/auth.php?api=SYNO.PhotoStation.Auth&method=checkauth&version=1", nil)
	hdrReq.Header.Set("X-SYNO-TOKEN", sid)
	hdrRec := httptest.NewRecorder()
	h.ServeHTTP(hdrRec, hdrReq)
	require.Equal(t, "alice", successData(t, hdrRec).(map[string]any)["username"])
	require.Equal(t, 106, errorCode(t, doRequest(t, h, http.MethodGet, "/auth.php?api=SYNO.PhotoStation.Auth&method=checkauth&version=1", nil)))

	// logout идемпотентен, чистит cookie и удаляет строку; повторный checkauth → 106
	rec = doRequest(t, h, http.MethodGet, "/auth.php?api=SYNO.PhotoStation.Auth&method=logout&version=1&PHPSESSID="+sid, nil)
	require.Equal(t, 200, rec.Code)
	require.Contains(t, rec.Body.String(), `"success":true`)
	require.Zero(t, requireCookie(t, rec, "PHPSESSID").MaxAge)
	require.Equal(t, 106, errorCode(t, doRequest(t, h, http.MethodGet, "/auth.php?api=SYNO.PhotoStation.Auth&method=checkauth&version=1&PHPSESSID="+sid, nil)))
	require.Contains(t, doRequest(t, h, http.MethodGet, "/auth.php?api=SYNO.PhotoStation.Auth&method=logout&version=1", nil).Body.String(), `"success":true`)
}

func TestAuthFailuresRateLimitAndSessionInvalidation(t *testing.T) {
	h, db := testHandler(t)
	createTestUser(t, db, "alice", "secret", false)
	createTestUser(t, db, "admin", "adminpw", true)
	now := time.Unix(1000, 0).UTC()
	h.now = func() time.Time { return now }
	h.limiter = newLoginLimiter(h.now)

	bad := url.Values{"api": {"SYNO.PhotoStation.Auth"}, "method": {"login"}, "version": {"1"}, "username": {"alice"}, "password": {"wrong"}}
	require.Equal(t, 407, errorCode(t, doRequest(t, h, http.MethodGet, "/auth.php?"+bad.Encode(), nil)))
	missing := url.Values{"api": {"SYNO.PhotoStation.Auth"}, "method": {"login"}, "version": {"1"}, "username": {"nobody"}, "password": {"x"}}
	require.Equal(t, 407, errorCode(t, doRequest(t, h, http.MethodGet, "/auth.php?"+missing.Encode(), nil)))
	empty := url.Values{"api": {"SYNO.PhotoStation.Auth"}, "method": {"login"}, "version": {"1"}, "username": {""}, "password": {"x"}}
	require.Equal(t, 101, errorCode(t, doRequest(t, h, http.MethodGet, "/auth.php?"+empty.Encode(), nil)))

	// 10 неудач на пару (IP, username) → 410 до bcrypt; X-Forwarded-For не помогает
	for i := 0; i < 9; i++ {
		doRequest(t, h, http.MethodGet, "/auth.php?"+bad.Encode(), nil)
	}
	req := httptest.NewRequest(http.MethodGet, "/auth.php?"+bad.Encode(), nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.9")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	require.Equal(t, 410, errorCode(t, rr))

	// окно истекает, успех сбрасывает пару; photo_login работает как login
	now = now.Add(16 * time.Minute)
	require.NotEqual(t, 410, errorCode(t, doRequest(t, h, http.MethodGet, "/auth.php?"+bad.Encode(), nil)))
	sid := loginSession(t, h, "alice", "secret")
	rec := doRequest(t, h, http.MethodGet, "/auth.php?api=SYNO.PhotoStation.Auth&method=photo_login&version=1&username=alice&password=secret", nil)
	require.Equal(t, "alice", successData(t, rec).(map[string]any)["username"])

	// истечение и удаление пользователя инвалидируют сессию
	require.NoError(t, db.Model(&models.DSPhotoSession{}).Where("token_hash = ?", hashSID(sid)).Update("expires_at", now.Add(-time.Minute)).Error)
	require.Equal(t, 106, errorCode(t, doRequest(t, h, http.MethodGet, "/auth.php?api=SYNO.PhotoStation.Auth&method=checkauth&version=1&PHPSESSID="+sid, nil)))
	sid2 := loginSession(t, h, "admin", "adminpw")
	var admin models.User
	require.NoError(t, db.Where("username = ?", "admin").First(&admin).Error)
	require.NoError(t, db.Delete(&admin).Error)
	require.Equal(t, 106, errorCode(t, doRequest(t, h, http.MethodGet, "/auth.php?api=SYNO.PhotoStation.Auth&method=checkauth&version=1&PHPSESSID="+sid2, nil)))
}
