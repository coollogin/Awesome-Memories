package dsphoto

import (
	"log/slog"
	"net/http"
	"os"
	"path"
	"time"

	"github.com/photoview/photoview/api/authorization"
	"gorm.io/gorm"
)

var logEndpoints = map[string]bool{
	"query.php":    true,
	"query.cgi":    true,
	"auth.php":     true,
	"info.php":     true,
	"album.php":    true,
	"photo.php":    true,
	"thumb.php":    true,
	"download.php": true,
	"file.php":     true,
}

var logAPIMethods = map[string]bool{
	"query":       true,
	"login":       true,
	"photo_login": true,
	"checkauth":   true,
	"logout":      true,
	"getinfo":     true,
	"list":        true,
	"get":         true,
	"getphoto":    true,
	"getvideo":    true,
}

type responseRecorder struct {
	http.ResponseWriter
	user, apiMethod string
	result          int
}

func (rr *responseRecorder) setResult(code int) { rr.result = code }

func setResultCode(w http.ResponseWriter, code int) {
	if rr, ok := w.(interface{ setResult(int) }); ok {
		rr.setResult(code)
	}
}

func setLogMethod(w http.ResponseWriter, method string) {
	if rr, ok := w.(*responseRecorder); ok {
		rr.apiMethod = method
	}
}

func setLogUser(w http.ResponseWriter, username string) {
	if rr, ok := w.(*responseRecorder); ok {
		rr.user = username
	}
}

type handler struct {
	db       *gorm.DB
	authz    authorization.Authorizer
	now      func() time.Time
	log      *slog.Logger
	limiter  *loginLimiter
	statFile func(string) (os.FileInfo, error)
}

func NewHandler(db *gorm.DB) http.Handler {
	return newHandler(db)
}

func newHandler(db *gorm.DB) *handler {
	h := &handler{
		db:       db,
		authz:    authorization.NewAuthorizer(db),
		now:      time.Now,
		log:      slog.Default(),
		statFile: os.Stat,
	}
	h.limiter = newLoginLimiter(h.now)
	return h
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	rr := &responseRecorder{ResponseWriter: w}
	start := time.Now()
	endpoint := logEndpoint(r.URL.Path)
	switch r.URL.Path {
	case "/file.php":
		writeError(rr, 517)
	case "/query.php", "/query.cgi":
		if !requireJSONMethod(rr, r) {
			break
		}
		h.handleQuery(rr, r)
	case "/auth.php":
		if !requireJSONMethod(rr, r) {
			break
		}
		h.handleAuth(rr, r)
	case "/info.php":
		if !requireJSONMethod(rr, r) {
			break
		}
		h.handleInfo(rr, r)
	case "/album.php":
		if !requireJSONMethod(rr, r) {
			break
		}
		h.handleAlbum(rr, r)
	case "/photo.php":
		if !requireJSONMethod(rr, r) {
			break
		}
		h.handlePhoto(rr, r)
	case "/thumb.php":
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeHTTPError(rr, http.StatusMethodNotAllowed, codeBadRequest)
			break
		}
		h.handleThumb(rr, r)
	case "/download.php":
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeHTTPError(rr, http.StatusMethodNotAllowed, codeBadRequest)
			break
		}
		h.handleDownload(rr, r)
	default:
		writeHTTPError(rr, http.StatusNotFound, codeNoSuchAPI)
	}
	apiMethod := rr.apiMethod
	if !logAPIMethods[apiMethod] {
		apiMethod = "unknown"
	}
	h.log.InfoContext(r.Context(), "dsphoto request",
		"endpoint", endpoint,
		"api_method", apiMethod,
		"user", rr.user,
		"result", rr.result,
		"duration_ms", time.Since(start).Milliseconds(),
	)
}

func logEndpoint(p string) string {
	base := path.Base(p)
	if logEndpoints[base] {
		return base
	}
	return "unknown"
}

func requireJSONMethod(w http.ResponseWriter, r *http.Request) bool {
	if r.Method == http.MethodGet {
		return true
	}
	if r.Method == http.MethodPost && r.Header.Get("Content-Type") != "" {
		return true
	}
	writeHTTPError(w, http.StatusMethodNotAllowed, codeBadRequest)
	return false
}
