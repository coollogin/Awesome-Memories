package dsphoto

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUnknownPathAndMethods(t *testing.T) {
	h, _ := testHandler(t)
	rec := serve(h, http.MethodGet, "/nope.php", nil) // без префикса: handler смонтирован через StripPrefix
	require.Equal(t, 404, rec.Code)
	require.JSONEq(t, `{"success":false,"error":{"code":102}}`, rec.Body.String())

	rec = serve(h, http.MethodPost, "/query.php?api=SYNO.API.Info&method=query&version=1", nil)
	require.Equal(t, 405, rec.Code)
	require.Equal(t, 101, errorCode(t, rec))

	// file.php не читает тело и всегда 517
	hits := 0
	body := readerFunc(func([]byte) (int, error) { hits++; return 0, io.EOF })
	req := httptest.NewRequest(http.MethodPost, "/file.php", body)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	require.Equal(t, 200, rr.Code)
	require.Equal(t, 517, errorCode(t, rr))
	require.Zero(t, hits)
}
