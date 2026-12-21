package dsphoto

import (
	"bytes"
	"log/slog"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNoSecretsInLogs(t *testing.T) {
	h, db := testHandler(t)
	var buf bytes.Buffer
	h.log = slog.New(slog.NewJSONHandler(&buf, nil))
	createTestUser(t, db, "alice", "super-secret-pw", false)
	sid := loginSession(t, h, "alice", "super-secret-pw")
	doRequest(t, h, http.MethodGet, "/auth.php?api=SYNO.PhotoStation.Auth&method=checkauth&version=1&PHPSESSID="+sid, nil)
	doRequest(t, h, http.MethodGet, "/auth.php?api=SYNO.PhotoStation.Auth&method=login&version=1&username=alice&password=wrong-secret-pw", nil)
	out := buf.String()
	require.NotContains(t, out, "super-secret-pw")
	require.NotContains(t, out, "wrong-secret-pw")
	require.NotContains(t, out, sid)
	require.NotContains(t, out, "PHPSESSID")
	require.NotContains(t, out, "X-SYNO-TOKEN")
	require.Contains(t, out, "dsphoto request")
	require.Contains(t, out, "alice")
}
