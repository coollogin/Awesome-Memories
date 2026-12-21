package dsphoto

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/photoview/photoview/api/utils"
	"github.com/stretchr/testify/require"
)

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	require.NoError(t, err)
	return u
}

func TestInfoDynamicFields(t *testing.T) {
	h, _ := testHandler(t)
	defer utils.ResetTestEndpoints()
	utils.ConfigureTestEndpoints(mustURL(t, "https://photos.example.org:8443/api"), mustURL(t, "http://127.0.0.1:4001/api"), nil)

	rec := doRequest(t, h, http.MethodGet, "/info.php?api=SYNO.PhotoStation.Info&method=getinfo&version=1", nil)
	require.Equal(t, 200, rec.Code)
	data := successData(t, rec).(map[string]any)
	require.Equal(t, "3400", data["version"])
	require.Equal(t, "Awesome Memories", data["title"])
	require.Equal(t, "https://photos.example.org:8443", data["external_host"])
	require.Equal(t, "", data["external_host_quickconnect"])
	require.Equal(t, false, data["allow_download_album"])
	require.Equal(t, true, data["allow_download_orig"])
	require.Equal(t, true, data["allow_download_video"])
	require.Equal(t, true, data["hide_search"])
	require.Equal(t, false, data["use_dsm_account"])
	require.Equal(t, false, data["reg_syno_user"])
	require.Equal(t, []any{}, data["social_network_list"])
	require.Equal(t, map[string]any{"desc_tag": false, "geo_tag": false, "people_tag": false}, data["virtual_tag"])

	// fallback: относительный endpoint → scheme://r.Host; TLS даёт https; мусорный Host → ""
	utils.ConfigureTestEndpoints(mustURL(t, "/api"), mustURL(t, "http://127.0.0.1:4001/api"), nil)
	req := httptest.NewRequest(http.MethodGet, "/info.php?api=SYNO.PhotoStation.Info&method=getinfo&version=1", nil)
	req.Host = "nas.local:5000"
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	require.Equal(t, "http://nas.local:5000", successData(t, rr).(map[string]any)["external_host"])
	req.TLS = &tls.ConnectionState{}
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	require.Equal(t, "https://nas.local:5000", successData(t, rr).(map[string]any)["external_host"])
	for _, host := range []string{"", "bad host", "evil/path", "a\tb", "user@host"} {
		require.Falsef(t, validHost(host), "host=%q", host)
	}
}
