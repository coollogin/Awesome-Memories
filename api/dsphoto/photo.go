package dsphoto

import (
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/photoview/photoview/api/graphql/models"
)

const (
	codePhotoBadParams    = 456
	codePhotoAccessDenied = 457
)

var photoWriteMethods = map[string]bool{
	"edit":   true,
	"copy":   true,
	"move":   true,
	"delete": true,
}

var photoUnsupportedParams = map[string]bool{
	"filter_public_share": true,
	"filter_shared_album": true,
	"filter_smart":        true,
	"filter_tag":          true,
	"color_label":         true,
	"gps":                 true,
	"taken_date":          true,
	"item_id":             true,
}

func (h *handler) handlePhoto(w http.ResponseWriter, r *http.Request) {
	p, code := requestParams(r, true)
	if code != 0 {
		writeError(w, code)
		return
	}
	method, code := parseCall(p, "SYNO.PhotoStation.Photo", []string{"list", "getinfo", "edit", "copy", "move", "delete"})
	if code != 0 {
		writeError(w, code)
		return
	}
	setLogMethod(w, method)
	if photoWriteMethods[method] {
		writeError(w, codeNoPermission)
		return
	}
	user := h.requireUser(w, r, p)
	if user == nil {
		return
	}
	lib, err := h.loadLibrary(user)
	if err != nil {
		h.log.Error("dsphoto library load failed", "error", err)
		writeError(w, codeUnknown)
		return
	}
	switch method {
	case "list":
		h.handlePhotoList(w, p, user, lib)
	case "getinfo":
		h.handlePhotoGetinfo(w, p, lib)
	}
}

type photoTypeFilter struct {
	photo bool
	video bool
}

func parsePhotoTypeFilter(raw string) (photoTypeFilter, bool) {
	var f photoTypeFilter
	anyValid := false
	for _, part := range strings.Split(raw, ",") {
		t := strings.TrimSpace(part)
		if t == "" {
			continue
		}
		switch t {
		case "photo":
			f.photo = true
			anyValid = true
		case "video":
			f.video = true
			anyValid = true
		default:
			return photoTypeFilter{}, false
		}
	}
	return f, anyValid
}

func hasUnsupportedPhotoParams(v url.Values) bool {
	for key, vals := range v {
		unsupported := photoUnsupportedParams[key] || (strings.HasPrefix(key, "filter_") && key != "filter_album")
		if !unsupported {
			continue
		}
		for _, val := range vals {
			if strings.TrimSpace(val) != "" {
				return true
			}
		}
	}
	return false
}

func (h *handler) writePhotoResolveError(w http.ResponseWriter, err error) {
	var accessErr *accessError
	if errors.As(err, &accessErr) {
		if accessErr.kind == accessNotFound {
			writeError(w, codePhotoAccessDenied)
		} else {
			writeError(w, codePhotoBadParams)
		}
		return
	}
	h.log.Error("dsphoto photo lookup failed", "error", err)
	writeError(w, codeUnknown)
}

func (h *handler) writePhotoMediaError(w http.ResponseWriter, err error) {
	var accessErr *accessError
	if errors.As(err, &accessErr) {
		writeError(w, codePhotoAccessDenied)
		return
	}
	h.log.Error("dsphoto media lookup failed", "error", err)
	writeError(w, codeUnknown)
}

type photoListEntry struct {
	typeOrder   int
	rowID       int
	media       *models.Media
	sharepath   string
	filenameKey string
	takenAt     time.Time
	createdAt   time.Time
}

func (h *handler) handlePhotoList(w http.ResponseWriter, p params, user *models.User, lib *library) {
	typeFilter, ok := parsePhotoTypeFilter(p.merged.Get("type"))
	if !ok {
		writeError(w, codePhotoBadParams)
		return
	}
	if hasUnsupportedPhotoParams(p.merged) {
		writeError(w, codePhotoBadParams)
		return
	}
	limit, offset, sortBy, direction, code := parseListParams(p.merged,
		[]string{"filename", "takendate", "createdate"}, "filename")
	if code != 0 {
		writeError(w, codePhotoBadParams)
		return
	}
	additional := parseAdditional(p.merged.Get("additional"))
	types := make([]models.MediaType, 0, 2)
	if typeFilter.photo {
		types = append(types, models.MediaTypePhoto)
	}
	if typeFilter.video {
		types = append(types, models.MediaTypeVideo)
	}

	var filterAlbum *models.Album
	if raw := p.merged.Get("filter_album"); raw != "" {
		d, err := decodeID(raw)
		if err != nil || d.kind != idKindAlbum || d.sharepath == "" {
			writeError(w, codePhotoBadParams)
			return
		}
		album, err := lib.resolveAlbum(d.sharepath, true)
		if err != nil {
			h.writePhotoResolveError(w, err)
			return
		}
		filterAlbum = album
	}

	var mediaList []models.Media
	if filterAlbum != nil {
		if err := h.db.Preload("MediaURL").Preload("Exif").Preload("VideoMetadata").Preload("Album").
			Where("album_id = ? AND type IN ?", filterAlbum.ID, types).Order("id ASC").Find(&mediaList).Error; err != nil {
			h.log.Error("dsphoto photo list load failed", "error", err)
			writeError(w, codeUnknown)
			return
		}
	} else {
		query := h.db.Preload("MediaURL").Preload("Exif").Preload("VideoMetadata").Preload("Album").
			Where("type IN ?", types)
		if !user.Admin {
			ids, err := h.authz.AccessibleAlbumIDs(user)
			if err != nil {
				h.log.Error("dsphoto accessible albums load failed", "error", err)
				writeError(w, codeUnknown)
				return
			}
			if len(ids) == 0 {
				query = query.Where("1 = 0")
			} else {
				query = query.Where("album_id IN ?", ids)
			}
		}
		if err := query.Order("id ASC").Find(&mediaList).Error; err != nil {
			h.log.Error("dsphoto photo list load failed", "error", err)
			writeError(w, codeUnknown)
			return
		}
	}

	entries := make([]photoListEntry, 0, len(mediaList))
	for i := range mediaList {
		m := &mediaList[i]
		sp, err := lib.albumSharepath(&m.Album)
		if err != nil {
			continue
		}
		taken := m.DateShot
		if m.Exif != nil && m.Exif.DateShot != nil {
			taken = *m.Exif.DateShot
		}
		order := 1
		if m.Type == models.MediaTypeVideo {
			order = 2
		}
		entries = append(entries, photoListEntry{
			typeOrder:   order,
			rowID:       m.ID,
			media:       m,
			sharepath:   sp,
			filenameKey: strings.ToLower(filepath.Base(m.Path)),
			takenAt:     taken,
			createdAt:   m.CreatedAt,
		})
	}

	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		cmp := 0
		switch sortBy {
		case "filename":
			cmp = strings.Compare(a.filenameKey, b.filenameKey)
		case "takendate":
			cmp = compareTime(a.takenAt, b.takenAt)
		case "createdate":
			cmp = compareTime(a.createdAt, b.createdAt)
		}
		if direction == "dsc" {
			cmp = -cmp
		}
		if cmp != 0 {
			return cmp < 0
		}
		if a.typeOrder != b.typeOrder {
			return a.typeOrder < b.typeOrder
		}
		return a.rowID < b.rowID
	})

	total := len(entries)
	start := offset
	if start > total {
		start = total
	}
	end := start + limit
	if end > total {
		end = total
	}
	page := entries[start:end]
	items := make([]item, 0, len(page))
	for i, e := range page {
		pos := offset + i
		items = append(items, buildMediaItem(lib, e.media, e.sharepath, additional, &pos))
	}
	writeSuccess(w, map[string]any{
		"total":  total,
		"offset": nextOffset(offset, len(page), total),
		"items":  items,
	})
}

func (h *handler) handlePhotoGetinfo(w http.ResponseWriter, p params, lib *library) {
	rawID := p.merged.Get("id")
	if rawID == "" {
		writeError(w, codePhotoBadParams)
		return
	}
	additional := parseAdditional(p.merged.Get("additional"))
	parts := strings.Split(rawID, ",")
	items := make([]item, 0, len(parts))
	for _, part := range parts {
		id := strings.TrimSpace(part)
		if id == "" {
			writeError(w, codePhotoBadParams)
			return
		}
		d, err := decodeID(id)
		if err != nil || (d.kind != idKindPhoto && d.kind != idKindVideo) {
			writeError(w, codePhotoBadParams)
			return
		}
		media, err := lib.resolveMedia(d)
		if err != nil {
			h.writePhotoMediaError(w, err)
			return
		}
		sp, err := lib.albumSharepath(&media.Album)
		if err != nil {
			h.writePhotoMediaError(w, err)
			return
		}
		items = append(items, buildMediaItem(lib, media, sp, additional, nil))
	}
	writeSuccess(w, items)
}
