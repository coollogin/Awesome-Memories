package dsphoto

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestQueryDiscovery(t *testing.T) {
	h, _ := testHandler(t)
	rec := serve(h, http.MethodGet, "/query.php?api=SYNO.API.Info&method=query&version=1&query=all", nil)
	require.Equal(t, 200, rec.Code)
	data := successData(t, rec).(map[string]any)
	require.Len(t, data, 7)
	require.Equal(t, map[string]any{"path": "query.php", "minVersion": 1.0, "maxVersion": 1.0}, data["SYNO.API.Info"])
	require.NotContains(t, data, "SYNO.PhotoStation.File")

	// фильтр: только известные запрошенные; пустой результат — {}
	filtered := successData(t, serve(h, http.MethodGet, "/query.php?api=SYNO.API.Info&method=query&version=1&query=SYNO.PhotoStation.Auth,Unknown", nil)).(map[string]any)
	require.Equal(t, []string{"SYNO.PhotoStation.Auth"}, keys(filtered))
	empty := successData(t, serve(h, http.MethodGet, "/query.php?api=SYNO.API.Info&method=query&version=1&query=Unknown", nil)).(map[string]any)
	require.Empty(t, empty)

	// query.cgi — алиас; POST form; multipart → 101; ошибки api/version/method
	require.Equal(t, 7, len(successData(t, serve(h, http.MethodGet, "/query.cgi?api=SYNO.API.Info&method=query&version=1", nil)).(map[string]any)))
	require.Equal(t, 7, len(successData(t, doRequest(t, h, http.MethodPost, "/query.php", url.Values{"api": {"SYNO.API.Info"}, "method": {"query"}, "version": {"1"}})).(map[string]any)))
	mp := httptest.NewRequest(http.MethodPost, "/query.php", strings.NewReader("--x"))
	mp.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	mrr := httptest.NewRecorder()
	h.ServeHTTP(mrr, mp)
	require.Equal(t, 101, errorCode(t, mrr))
	require.Equal(t, 102, errorCode(t, serve(h, http.MethodGet, "/query.php?api=Other&method=query&version=1", nil)))
	require.Equal(t, 104, errorCode(t, serve(h, http.MethodGet, "/query.php?api=SYNO.API.Info&method=query&version=2", nil)))
	require.Equal(t, 103, errorCode(t, serve(h, http.MethodGet, "/query.php?api=SYNO.API.Info&method=nope&version=1", nil)))
	require.Equal(t, 101, errorCode(t, serve(h, http.MethodGet, "/query.php?method=query&version=1", nil)))
}
