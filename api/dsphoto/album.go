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

const codeAlbumNotFound = 417

var albumWriteMethods = map[string]bool{
	"create":           true,
	"edit":             true,
	"delete":           true,
	"arrangeitem":      true,
	"move":             true,
	"cleararrangeitem": true,
	"cancel":           true,
}

var albumAdvancedParams = map[string]bool{
	"keyword":    true,
	"date":       true,
	"desc_tag":   true,
	"people_tag": true,
	"geo_tag":    true,
	"camera":     true,
	"model":      true,
	"exposure":   true,
	"aperture":   true,
	"iso":        true,
	"focal":      true,
	"lens":       true,
	"flash":      true,
	"rating":     true,
	"albums":     true,
}

func (h *handler) requireUser(w http.ResponseWriter, r *http.Request, p params) *models.User {
	sid := h.sidFromRequest(r, p)
	user, _, err := h.lookupSession(sid)
	if err != nil {
		h.log.Error("dsphoto session lookup failed", "error", err)
		writeError(w, codeUnknown)
		return nil
	}
	if user == nil {
		writeError(w, codeSessionTimeout)
		return nil
	}
	setLogUser(w, user.Username)
	return user
}

func (h *handler) writeAlbumResolveError(w http.ResponseWriter, err error) {
	var accessErr *accessError
	if errors.As(err, &accessErr) {
		if accessErr.kind == accessNotFound {
			writeError(w, codeAlbumNotFound)
		} else {
			writeError(w, codeBadRequest)
		}
		return
	}
	h.log.Error("dsphoto album lookup failed", "error", err)
	writeError(w, codeUnknown)
}

func (h *handler) handleAlbum(w http.ResponseWriter, r *http.Request) {
	p, code := requestParams(r, true)
	if code != 0 {
		writeError(w, code)
		return
	}
	method, code := parseCall(p, "SYNO.PhotoStation.Album", []string{
		"list", "getinfo", "create", "edit", "delete", "arrangeitem", "move", "cleararrangeitem", "cancel",
	})
	if code != 0 {
		writeError(w, code)
		return
	}
	setLogMethod(w, method)
	if albumWriteMethods[method] {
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
		h.handleAlbumList(w, p, user, lib)
	case "getinfo":
		h.handleAlbumGetinfo(w, p, lib)
	}
}

func hasAdvancedAlbumParams(v url.Values) bool {
	for key, vals := range v {
		if !albumAdvancedParams[key] && !strings.HasSuffix(key, "_op") && !strings.HasPrefix(key, "filter_") {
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

type albumTypeFilter struct {
	album bool
	photo bool
	video bool
}

func parseAlbumTypeFilter(raw string) (albumTypeFilter, bool) {
	var f albumTypeFilter
	anyValid := false
	for _, part := range strings.Split(raw, ",") {
		t := strings.TrimSpace(part)
		if t == "" {
			continue
		}
		switch t {
		case "album":
			f.album = true
			anyValid = true
		case "photo":
			f.photo = true
			anyValid = true
		case "video":
			f.video = true
			anyValid = true
		default:
			return albumTypeFilter{}, false
		}
	}
	return f, anyValid
}

type albumListEntry struct {
	kind        string
	typeOrder   int
	rowID       int
	album       *models.Album
	media       *models.Media
	sharepath   string
	mediaShare  string
	filenameKey string
	takenAt     time.Time
	createdAt   time.Time
	mtime       time.Time
}

func compareTime(a, b time.Time) int {
	if a.Before(b) {
		return -1
	}
	if a.After(b) {
		return 1
	}
	return 0
}

func (h *handler) handleAlbumList(w http.ResponseWriter, p params, user *models.User, lib *library) {
	typeFilter, ok := parseAlbumTypeFilter(p.merged.Get("type"))
	if !ok {
		writeError(w, codeBadRequest)
		return
	}
	if hasAdvancedAlbumParams(p.merged) {
		writeError(w, codeBadRequest)
		return
	}
	limit, offset, sortBy, direction, code := parseListParams(p.merged,
		[]string{"filename", "takendate", "createdate", "preference", "mtime"}, "filename")
	if code != 0 {
		writeError(w, code)
		return
	}
	if sortBy == "preference" {
		sortBy = "filename"
		direction = "asc"
	}
	additional := parseAdditional(p.merged.Get("additional"))

	var (
		selected   *models.Album
		selectedSP string
		virtual    bool
	)
	rawID := p.merged.Get("id")
	if rawID != "" {
		d, err := decodeID(rawID)
		if err != nil || d.kind != idKindAlbum || d.sharepath == "" {
			writeError(w, codeBadRequest)
			return
		}
		album, err := lib.resolveAlbum(d.sharepath, true)
		if err != nil {
			h.writeAlbumResolveError(w, err)
			return
		}
		selected = album
		selectedSP = d.sharepath
	} else if lib.single && len(lib.roots) == 1 {
		root := lib.roots[0].album
		selected = &root
		selectedSP = ""
	} else {
		virtual = true
	}

	var entries []albumListEntry
	if virtual {
		if typeFilter.album {
			for i := range lib.roots {
				a := &lib.roots[i].album
				sp := lib.rootSharepath(i)
				entries = append(entries, albumListEntry{
					kind:        "album",
					typeOrder:   0,
					rowID:       a.ID,
					album:       a,
					sharepath:   sp,
					filenameKey: strings.ToLower(a.Title),
					takenAt:     a.CreatedAt,
					createdAt:   a.CreatedAt,
					mtime:       a.CreatedAt,
				})
			}
		}
	} else if selected != nil {
		if typeFilter.album {
			var children []models.Album
			if err := h.db.Where("parent_album_id = ?", selected.ID).Order("id ASC").Find(&children).Error; err != nil {
				h.log.Error("dsphoto album children load failed", "error", err)
				writeError(w, codeUnknown)
				return
			}
			for i := range children {
				a := &children[i]
				readable, err := lib.authz.CanReadAlbum(user, a)
				if err != nil {
					h.log.Error("dsphoto album access check failed", "error", err)
					writeError(w, codeUnknown)
					return
				}
				if !readable {
					continue
				}
				sp, err := lib.albumSharepath(a)
				if err != nil {
					continue
				}
				nameKey := a.Title
				if nameKey == "" {
					nameKey = sp
					if idx := strings.LastIndexByte(nameKey, '/'); idx >= 0 {
						nameKey = nameKey[idx+1:]
					}
				}
				entries = append(entries, albumListEntry{
					kind:        "album",
					typeOrder:   0,
					rowID:       a.ID,
					album:       a,
					sharepath:   sp,
					filenameKey: strings.ToLower(nameKey),
					takenAt:     a.CreatedAt,
					createdAt:   a.CreatedAt,
					mtime:       a.CreatedAt,
				})
			}
		}
		if typeFilter.photo || typeFilter.video {
			types := make([]models.MediaType, 0, 2)
			if typeFilter.photo {
				types = append(types, models.MediaTypePhoto)
			}
			if typeFilter.video {
				types = append(types, models.MediaTypeVideo)
			}
			var mediaList []models.Media
			if err := h.db.Preload("MediaURL").Preload("Exif").Preload("VideoMetadata").Preload("Album").
				Where("album_id = ? AND type IN ?", selected.ID, types).Order("id ASC").Find(&mediaList).Error; err != nil {
				h.log.Error("dsphoto album media load failed", "error", err)
				writeError(w, codeUnknown)
				return
			}
			for i := range mediaList {
				m := &mediaList[i]
				taken := m.DateShot
				if m.Exif != nil && m.Exif.DateShot != nil {
					taken = *m.Exif.DateShot
				}
				mtime := m.DateShot
				if sortBy == "mtime" {
					if info, err := h.statFile(m.Path); err == nil {
						mtime = info.ModTime()
					}
				}
				order := 1
				if m.Type == models.MediaTypeVideo {
					order = 2
				}
				entries = append(entries, albumListEntry{
					kind:        string(m.Type),
					typeOrder:   order,
					rowID:       m.ID,
					media:       m,
					mediaShare:  selectedSP,
					filenameKey: strings.ToLower(filepath.Base(m.Path)),
					takenAt:     taken,
					createdAt:   m.CreatedAt,
					mtime:       mtime,
				})
			}
		}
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
		case "mtime":
			cmp = compareTime(a.mtime, b.mtime)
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
		if e.kind == "album" {
			it, err := buildAlbumItem(h.db, lib, e.album, e.sharepath, additional, false)
			if err != nil {
				h.log.Error("dsphoto album item build failed", "error", err)
				writeError(w, codeUnknown)
				return
			}
			items = append(items, it)
			continue
		}
		pos := offset + i
		items = append(items, buildMediaItem(lib, e.media, e.mediaShare, additional, &pos))
	}
	writeSuccess(w, map[string]any{
		"total":  total,
		"offset": nextOffset(offset, len(page), total),
		"items":  items,
	})
}

func (h *handler) handleAlbumGetinfo(w http.ResponseWriter, p params, lib *library) {
	additional := parseAdditional(p.merged.Get("additional"))
	items := make([]item, 0)
	rawID := p.merged.Get("id")
	if rawID == "" {
		if !lib.single || len(lib.roots) != 1 {
			writeError(w, codeBadRequest)
			return
		}
		root := lib.roots[0].album
		it, err := buildAlbumItem(h.db, lib, &root, "", additional, true)
		if err != nil {
			h.log.Error("dsphoto album item build failed", "error", err)
			writeError(w, codeUnknown)
			return
		}
		it.ID = ""
		items = append(items, it)
	} else {
		for _, part := range strings.Split(rawID, ",") {
			id := strings.TrimSpace(part)
			if id == "" {
				writeError(w, codeBadRequest)
				return
			}
			d, err := decodeID(id)
			if err != nil || d.kind != idKindAlbum || d.sharepath == "" {
				writeError(w, codeBadRequest)
				return
			}
			album, err := lib.resolveAlbum(d.sharepath, true)
			if err != nil {
				h.writeAlbumResolveError(w, err)
				return
			}
			it, err := buildAlbumItem(h.db, lib, album, d.sharepath, additional, true)
			if err != nil {
				h.log.Error("dsphoto album item build failed", "error", err)
				writeError(w, codeUnknown)
				return
			}
			it.ID = encodeAlbumID(d.sharepath)
			items = append(items, it)
		}
	}
	writeSuccess(w, map[string]any{"items": items})
}
