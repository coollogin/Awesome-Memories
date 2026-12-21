package dsphoto

import (
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"

	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/graphql/models"
)

const (
	allowDownloadOrig  = true
	allowDownloadVideo = true
)

const (
	codeDownloadBadParams    = 506
	codeDownloadAccessDenied = 507
	codeDownloadNotFound     = 508
)

func (h *handler) handleDownload(w http.ResponseWriter, r *http.Request) {
	p, code := requestParams(r, false)
	if code != 0 {
		writeErrorMethodAware(w, r, code)
		return
	}
	_, code = parseCall(p, "SYNO.PhotoStation.Download", []string{"getphoto", "getvideo"})
	if code != 0 {
		writeErrorMethodAware(w, r, code)
		return
	}
	setLogMethod(w, p.merged.Get("method"))
	sid := h.sidFromRequest(r, p)
	user, _, err := h.lookupSession(sid)
	if err != nil {
		h.log.Error("dsphoto session lookup failed", "error", err)
		writeErrorMethodAware(w, r, codeUnknown)
		return
	}
	if user == nil {
		writeErrorMethodAware(w, r, codeSessionTimeout)
		return
	}
	setLogUser(w, user.Username)
	method := p.merged.Get("method")
	rawID := p.merged.Get("id")
	if rawID == "" {
		writeErrorMethodAware(w, r, codeDownloadBadParams)
		return
	}
	d, err := decodeID(rawID)
	if err != nil {
		writeErrorMethodAware(w, r, codeDownloadBadParams)
		return
	}
	expectedKind := idKindPhoto
	if method == "getvideo" {
		expectedKind = idKindVideo
	}
	if d.kind != expectedKind {
		writeErrorMethodAware(w, r, codeDownloadBadParams)
		return
	}
	perm := authorization.PermissionRead
	if method == "getphoto" {
		perm = authorization.PermissionDownload
	}
	lib, err := h.loadLibraryWithPermission(user, perm)
	if err != nil {
		h.log.Error("dsphoto library load failed", "error", err)
		writeErrorMethodAware(w, r, codeUnknown)
		return
	}
	media, err := lib.resolveMediaFor(d, perm)
	if err != nil {
		var accessErr *accessError
		if errors.As(err, &accessErr) {
			if accessErr.kind == accessNotFound {
				writeErrorMethodAware(w, r, codeDownloadAccessDenied)
			} else {
				writeErrorMethodAware(w, r, codeDownloadBadParams)
			}
			return
		}
		h.log.Error("dsphoto download resolve failed", "error", err)
		writeErrorMethodAware(w, r, codeUnknown)
		return
	}
	if string(media.Type) != string(expectedKind) {
		writeErrorMethodAware(w, r, codeDownloadBadParams)
		return
	}
	if method == "getphoto" && !allowDownloadOrig {
		writeErrorMethodAware(w, r, codeDownloadAccessDenied)
		return
	}
	if method == "getvideo" && !allowDownloadVideo {
		writeErrorMethodAware(w, r, codeDownloadAccessDenied)
		return
	}
	if err := (authorization.AuditRecorder{DB: h.db}).RecordAdminBypass(nil, user, "media", &media.ID, method); err != nil {
		h.log.Error("dsphoto admin bypass audit failed", "error", err)
		writeErrorMethodAware(w, r, codeUnknown)
		return
	}
	contentType := ""
	for i := range media.MediaURL {
		if media.MediaURL[i].Purpose == models.MediaOriginal {
			contentType = media.MediaURL[i].ContentType
			break
		}
	}
	path := media.Path
	if contentType == "" {
		contentType = mime.TypeByExtension(filepath.Ext(path))
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	disposition := "inline"
	if method == "getphoto" {
		disposition = fmt.Sprintf("attachment; filename*=UTF-8''%s", url.PathEscape(filepath.Base(path)))
	}
	serveOriginal(w, r, media, contentType, disposition)
}

func serveOriginal(w http.ResponseWriter, r *http.Request, m *models.Media, contentType, disposition string) {
	if m == nil {
		writeErrorMethodAware(w, r, codeDownloadNotFound)
		return
	}
	path := m.Path
	f, err := os.Open(path)
	if err != nil {
		writeErrorMethodAware(w, r, codeDownloadNotFound)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		writeErrorMethodAware(w, r, codeDownloadNotFound)
		return
	}
	if contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}
	if disposition != "" {
		w.Header().Set("Content-Disposition", disposition)
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	http.ServeContent(w, r, filepath.Base(path), st.ModTime(), f)
}
