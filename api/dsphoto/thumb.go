package dsphoto

import (
	"errors"
	"mime"
	"net/http"
	"os"
	"path/filepath"

	"github.com/photoview/photoview/api/graphql/models"
	"gorm.io/gorm"
)

const (
	codeThumbBadParams    = 501
	codeThumbAccessDenied = 502
	codeThumbNoCover      = 503
	codeThumbNotFound     = 504
)

func (h *handler) handleThumb(w http.ResponseWriter, r *http.Request) {
	p, code := requestParams(r, false)
	if code != 0 {
		writeErrorMethodAware(w, r, code)
		return
	}
	method, code := parseCall(p, "SYNO.PhotoStation.Thumb", []string{"get"})
	if code != 0 {
		writeErrorMethodAware(w, r, code)
		return
	}
	setLogMethod(w, method)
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
	rawID := p.merged.Get("id")
	if rawID == "" {
		writeErrorMethodAware(w, r, codeThumbBadParams)
		return
	}
	d, err := decodeID(rawID)
	if err != nil {
		writeErrorMethodAware(w, r, codeThumbBadParams)
		return
	}
	size := p.merged.Get("size")
	if size == "" {
		size = "small"
	}
	if size != "small" && size != "large" && size != "preview" {
		writeErrorMethodAware(w, r, codeThumbBadParams)
		return
	}
	lib, err := h.loadLibrary(user)
	if err != nil {
		h.log.Error("dsphoto library load failed", "error", err)
		writeErrorMethodAware(w, r, codeUnknown)
		return
	}

	switch d.kind {
	case idKindAlbum:
		album, err := lib.resolveAlbum(d.sharepath, true)
		if err != nil {
			h.writeThumbResolveError(w, r, err)
			return
		}
		cover, err := album.Thumbnail(h.db)
		if err != nil {
			h.log.Error("dsphoto album thumbnail lookup failed", "error", err)
			writeErrorMethodAware(w, r, codeUnknown)
			return
		}
		if cover == nil {
			writeErrorMethodAware(w, r, codeThumbNoCover)
			return
		}
		var coverAlbum models.Album
		if err := h.db.First(&coverAlbum, cover.AlbumID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				writeErrorMethodAware(w, r, codeThumbAccessDenied)
				return
			}
			h.log.Error("dsphoto cover album lookup failed", "error", err)
			writeErrorMethodAware(w, r, codeUnknown)
			return
		}
		readable, err := lib.authz.CanReadAlbum(user, &coverAlbum)
		if err != nil {
			h.log.Error("dsphoto cover album access check failed", "error", err)
			writeErrorMethodAware(w, r, codeUnknown)
			return
		}
		if !readable {
			writeErrorMethodAware(w, r, codeThumbAccessDenied)
			return
		}
		inSubtree, err := albumSubtreeContains(h.db, album.ID, &coverAlbum)
		if err != nil {
			h.log.Error("dsphoto cover album subtree check failed", "error", err)
			writeErrorMethodAware(w, r, codeUnknown)
			return
		}
		if !inSubtree {
			writeErrorMethodAware(w, r, codeThumbAccessDenied)
			return
		}
		var media models.Media
		if err := h.db.Preload("MediaURL").Preload("Album").First(&media, cover.ID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				writeErrorMethodAware(w, r, codeThumbAccessDenied)
				return
			}
			h.log.Error("dsphoto cover media load failed", "error", err)
			writeErrorMethodAware(w, r, codeUnknown)
			return
		}
		h.serveThumb(w, r, &media, size)
	case idKindPhoto, idKindVideo:
		media, err := lib.resolveMedia(d)
		if err != nil {
			h.writeThumbResolveError(w, r, err)
			return
		}
		h.serveThumb(w, r, media, size)
	default:
		writeErrorMethodAware(w, r, codeThumbBadParams)
	}
}

func (h *handler) writeThumbResolveError(w http.ResponseWriter, r *http.Request, err error) {
	var accessErr *accessError
	if errors.As(err, &accessErr) {
		if accessErr.kind == accessNotFound {
			writeErrorMethodAware(w, r, codeThumbAccessDenied)
		} else {
			writeErrorMethodAware(w, r, codeThumbBadParams)
		}
		return
	}
	h.log.Error("dsphoto thumbnail resolve failed", "error", err)
	writeErrorMethodAware(w, r, codeUnknown)
}

func albumSubtreeContains(db *gorm.DB, albumID int, coverAlbum *models.Album) (bool, error) {
	if coverAlbum == nil {
		return false, nil
	}
	current := *coverAlbum
	visited := make(map[int]bool)
	for depth := 0; depth < 1000; depth++ {
		if current.ID == albumID {
			return true, nil
		}
		if visited[current.ID] {
			return false, nil
		}
		visited[current.ID] = true
		if current.ParentAlbumID == nil {
			return false, nil
		}
		var parent models.Album
		if err := db.First(&parent, *current.ParentAlbumID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return false, nil
			}
			return false, err
		}
		current = parent
	}
	return false, nil
}

func selectThumbURL(m *models.Media, size string) *models.MediaURL {
	if m == nil {
		return nil
	}
	if m.Type == models.MediaTypeVideo {
		for i := range m.MediaURL {
			if m.MediaURL[i].Purpose == models.VideoThumbnail {
				u := m.MediaURL[i]
				return &u
			}
		}
		return nil
	}
	if size == "large" {
		for i := range m.MediaURL {
			if m.MediaURL[i].Purpose == models.PhotoHighRes {
				u := m.MediaURL[i]
				return &u
			}
		}
		for i := range m.MediaURL {
			if m.MediaURL[i].Purpose == models.MediaOriginal && isWebMimetype(m.MediaURL[i].ContentType) {
				u := m.MediaURL[i]
				return &u
			}
		}
		return nil
	}
	for i := range m.MediaURL {
		if m.MediaURL[i].Purpose == models.PhotoThumbnail {
			u := m.MediaURL[i]
			return &u
		}
	}
	return nil
}

func (h *handler) serveThumb(w http.ResponseWriter, r *http.Request, m *models.Media, size string) {
	u := selectThumbURL(m, size)
	if u == nil {
		writeErrorMethodAware(w, r, codeThumbNotFound)
		return
	}
	h.serveMediaFile(w, r, u, m)
}

func (h *handler) serveMediaFile(w http.ResponseWriter, r *http.Request, u *models.MediaURL, m *models.Media) {
	if u == nil || m == nil {
		writeErrorMethodAware(w, r, codeThumbNotFound)
		return
	}
	u.Media = m
	cachedPath, err := u.CachedPath()
	if err != nil {
		writeErrorMethodAware(w, r, codeThumbNotFound)
		return
	}
	f, err := os.Open(cachedPath)
	if err != nil {
		writeErrorMethodAware(w, r, codeThumbNotFound)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		writeErrorMethodAware(w, r, codeThumbNotFound)
		return
	}
	if u.ContentType != "" {
		w.Header().Set("Content-Type", u.ContentType)
	} else if ct := mime.TypeByExtension(filepath.Ext(u.MediaName)); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	http.ServeContent(w, r, u.MediaName, st.ModTime(), f)
}
