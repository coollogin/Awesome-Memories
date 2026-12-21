package dsphoto

import (
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/scanner/media_type"
	"gorm.io/gorm"
)

type item struct {
	ID              string     `json:"id"`
	Type            string     `json:"type"`
	Pos             *int       `json:"pos,omitempty"`
	Info            any        `json:"info"`
	Additional      any        `json:"additional"`
	ThumbnailStatus string     `json:"thumbnail_status,omitempty"`
	Cover           *coverInfo `json:"cover,omitempty"`
}

type coverInfo struct {
	W    int    `json:"w"`
	H    int    `json:"h"`
	Hash string `json:"hash"`
}

type thumbSize struct {
	ResolutionX int   `json:"resolutionx"`
	ResolutionY int   `json:"resolutiony"`
	Mtime       int64 `json:"mtime"`
}

func parseAdditional(raw string) []string {
	if raw == "" {
		return nil
	}
	seen := make(map[string]bool)
	var out []string
	for _, part := range strings.Split(raw, ",") {
		key := strings.TrimSpace(part)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, key)
	}
	return out
}

func parseListParams(v url.Values, allowedSort []string, defaultSort string) (limit, offset int, sortBy, direction string, code int) {
	limitRaw := strings.TrimSpace(v.Get("limit"))
	offsetRaw := strings.TrimSpace(v.Get("offset"))
	if limitRaw == "" || offsetRaw == "" {
		return 0, 0, "", "", codeBadRequest
	}
	limit, err := strconv.Atoi(limitRaw)
	if err != nil || limit <= 0 {
		return 0, 0, "", "", codeBadRequest
	}
	if limit > 500 {
		limit = 500
	}
	offset, err = strconv.Atoi(offsetRaw)
	if err != nil || offset < 0 {
		return 0, 0, "", "", codeBadRequest
	}
	sortBy = strings.TrimSpace(v.Get("sort_by"))
	if sortBy == "" {
		sortBy = defaultSort
	}
	allowed := false
	for _, s := range allowedSort {
		if sortBy == s {
			allowed = true
			break
		}
	}
	if !allowed {
		return 0, 0, "", "", codeBadRequest
	}
	direction = strings.TrimSpace(v.Get("sort_direction"))
	if direction == "" {
		direction = "asc"
	}
	if direction != "asc" && direction != "dsc" {
		return 0, 0, "", "", codeBadRequest
	}
	return limit, offset, sortBy, direction, 0
}

func nextOffset(offset, returned, total int) int {
	if offset >= total {
		return total
	}
	next := offset + returned
	if next > total {
		return total
	}
	return next
}

func formatTimeUTC(t time.Time) string {
	return t.UTC().Format("2006-01-02 15:04:05")
}

func selectThumbSize(m *models.Media) (preview, small, large thumbSize) {
	if m == nil {
		return preview, small, large
	}
	for _, u := range m.MediaURL {
		if u.Purpose == models.PhotoThumbnail || u.Purpose == models.VideoThumbnail {
			ts := thumbSize{ResolutionX: u.Width, ResolutionY: u.Height, Mtime: cachedMtime(m, u)}
			preview, small = ts, ts
			break
		}
	}
	for _, u := range m.MediaURL {
		if u.Purpose == models.PhotoHighRes {
			return preview, small, thumbSize{ResolutionX: u.Width, ResolutionY: u.Height, Mtime: cachedMtime(m, u)}
		}
	}
	if m.Type == models.MediaTypePhoto {
		for _, u := range m.MediaURL {
			if u.Purpose == models.MediaOriginal && isWebMimetype(u.ContentType) {
				return preview, small, thumbSize{ResolutionX: u.Width, ResolutionY: u.Height, Mtime: cachedMtime(m, u)}
			}
		}
	}
	return preview, small, large
}

func cachedMtime(m *models.Media, u models.MediaURL) int64 {
	u.Media = m
	p, err := u.CachedPath()
	if err != nil {
		return 0
	}
	info, err := os.Stat(p)
	if err != nil {
		return 0
	}
	return info.ModTime().Unix()
}

func isWebMimetype(ct string) bool {
	for _, mt := range media_type.WebMimetypes {
		if strings.EqualFold(ct, mt) {
			return true
		}
	}
	return false
}

func thumbSizePayload(preview, small, large thumbSize) map[string]any {
	return map[string]any{
		"preview": preview,
		"small":   small,
		"large":   large,
		"sig":     "",
	}
}

func buildMediaItem(lib *library, m *models.Media, albumSharepath string, additional []string, pos *int) item {
	if m == nil {
		return item{Type: "photo", ThumbnailStatus: "small,large"}
	}
	name := filepath.Base(m.Path)
	title := strings.TrimSuffix(name, filepath.Ext(name))
	description := ""
	if m.Exif != nil && m.Exif.Description != nil {
		description = *m.Exif.Description
	}
	takenTime := m.DateShot
	if m.Exif != nil && m.Exif.DateShot != nil {
		takenTime = *m.Exif.DateShot
	}
	var size int64
	for _, u := range m.MediaURL {
		if u.Purpose == models.MediaOriginal {
			size = u.FileSize
			break
		}
	}
	resX, resY := mediaResolution(m)
	lat, lng := 0.0, 0.0
	if m.Exif != nil && m.Exif.GPSLatitude != nil && m.Exif.GPSLongitude != nil {
		lat, lng = *m.Exif.GPSLatitude, *m.Exif.GPSLongitude
	}
	info := map[string]any{
		"name":           name,
		"title":          title,
		"description":    description,
		"createdate":     formatTimeUTC(m.CreatedAt),
		"takendate":      formatTimeUTC(takenTime),
		"size":           size,
		"resolutionx":    resX,
		"resolutiony":    resY,
		"rotated":        false,
		"rotate_version": 0,
		"rotation":       1,
		"rating":         0,
		"lat":            lat,
		"lng":            lng,
		"gps":            map[string]any{"lat": lat, "lng": lng},
		"sharepath":      albumSharepath,
		"type":           "private",
		"hits":           "0",
		"duration":       mediaDurationSeconds(m),
	}
	kind := idKind(m.Type)
	return item{
		ID:              encodeMediaID(kind, albumSharepath, name),
		Type:            string(m.Type),
		Pos:             pos,
		Info:            info,
		Additional:      buildMediaAdditional(m, additional),
		ThumbnailStatus: "small,large",
	}
}

func mediaResolution(m *models.Media) (int, int) {
	priorities := []models.MediaPurpose{
		models.PhotoHighRes,
		models.PhotoThumbnail,
		models.VideoThumbnail,
		models.MediaOriginal,
	}
	for _, purpose := range priorities {
		for _, u := range m.MediaURL {
			if u.Purpose == purpose && (u.Width > 0 || u.Height > 0) {
				return u.Width, u.Height
			}
		}
	}
	if m.VideoMetadata != nil {
		return m.VideoMetadata.Width, m.VideoMetadata.Height
	}
	return 0, 0
}

func mediaDurationSeconds(m *models.Media) int {
	if m == nil || m.VideoMetadata == nil || m.VideoMetadata.Duration <= 0 {
		return 0
	}
	return int(m.VideoMetadata.Duration)
}

func mediaOriginalSize(m *models.Media) int64 {
	for _, u := range m.MediaURL {
		if u.Purpose == models.MediaOriginal {
			return u.FileSize
		}
	}
	return 0
}

func videoBitrateValue(m *models.Media) int64 {
	if m == nil || m.VideoMetadata == nil || m.VideoMetadata.Bitrate == nil {
		return 0
	}
	v, err := strconv.ParseInt(strings.TrimSpace(*m.VideoMetadata.Bitrate), 10, 64)
	if err != nil || v < 0 {
		return 0
	}
	return v
}

func videoContainer(m *models.Media) string {
	if m == nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(filepath.Ext(m.Path)), ".")
}

func videoCodecPayload(m *models.Media) map[string]any {
	codec := ""
	if m != nil && m.VideoMetadata != nil && m.VideoMetadata.Codec != nil {
		codec = *m.VideoMetadata.Codec
	}
	resX, resY := 0, 0
	if m != nil && m.VideoMetadata != nil {
		resX, resY = m.VideoMetadata.Width, m.VideoMetadata.Height
	} else if m != nil {
		resX, resY = mediaResolution(m)
	}
	return map[string]any{
		"container":     videoContainer(m),
		"vcodec":        codec,
		"acodec":        "",
		"resolutionx":   resX,
		"resolutiony":   resY,
		"video_bitrate": videoBitrateValue(m),
		"audio_bitrate": int64(0),
	}
}

func videoQualityPayload(m *models.Media) []map[string]any {
	codec := videoCodecPayload(m)
	return []map[string]any{{
		"id":            strconv.Itoa(int(m.ID)),
		"container":     codec["container"],
		"vcodec":        codec["vcodec"],
		"acodec":        codec["acodec"],
		"profile_name":  "",
		"resolutionx":   codec["resolutionx"],
		"resolutiony":   codec["resolutiony"],
		"video_bitrate": codec["video_bitrate"],
		"audio_bitrate": codec["audio_bitrate"],
		"filesize":      mediaOriginalSize(m),
	}}
}

func buildMediaAdditional(m *models.Media, additional []string) any {
	if len(additional) == 0 {
		return nil
	}
	add := make(map[string]any)
	for _, key := range additional {
		switch key {
		case "photo_exif":
			if m.Type == models.MediaTypePhoto {
				add["photo_exif"] = buildPhotoEXIF(m.Exif)
			}
		case "video_codec":
			if m.Type == models.MediaTypeVideo {
				add["video_codec"] = videoCodecPayload(m)
			}
		case "video_quality":
			if m.Type == models.MediaTypeVideo {
				add["video_quality"] = videoQualityPayload(m)
			}
		case "thumb_size":
			preview, small, large := selectThumbSize(m)
			add["thumb_size"] = thumbSizePayload(preview, small, large)
		}
	}
	if len(add) == 0 {
		return nil
	}
	return add
}

func buildPhotoEXIF(exif *models.MediaEXIF) map[string]any {
	out := map[string]any{
		"takendate":    "",
		"camera":       "",
		"camera_model": "",
		"exposure":     "",
		"aperture":     "",
		"iso":          int64(0),
		"gps":          map[string]any{"lat": float64(0), "lng": float64(0)},
		"version":      1,
		"focal_length": "",
		"lens":         "",
		"flash":        "",
	}
	if exif == nil {
		return out
	}
	if exif.DateShot != nil {
		out["takendate"] = formatTimeUTC(*exif.DateShot)
	}
	if exif.Maker != nil {
		out["camera"] = *exif.Maker
	}
	if exif.Camera != nil {
		out["camera_model"] = *exif.Camera
	}
	if exif.Exposure != nil {
		out["exposure"] = formatExposure(*exif.Exposure)
	}
	if exif.Aperture != nil {
		out["aperture"] = fmt.Sprintf("f/%.1f", *exif.Aperture)
	}
	if exif.Iso != nil {
		out["iso"] = *exif.Iso
	}
	if exif.FocalLength != nil {
		out["focal_length"] = fmt.Sprintf("%.1f mm", *exif.FocalLength)
	}
	if exif.Lens != nil {
		out["lens"] = *exif.Lens
	}
	if exif.Flash != nil {
		out["flash"] = strconv.FormatInt(*exif.Flash, 10)
	}
	if exif.GPSLatitude != nil && exif.GPSLongitude != nil {
		out["gps"] = map[string]any{
			"lat": *exif.GPSLatitude,
			"lng": *exif.GPSLongitude,
		}
	}
	return out
}

func formatExposure(v float64) string {
	if v > 0 && v < 1 {
		denom := int(math.Round(1 / v))
		if denom < 1 {
			denom = 1
		}
		return fmt.Sprintf("1/%d sec.", denom)
	}
	return strconv.FormatFloat(v, 'f', -1, 64) + " sec."
}

func buildAlbumItem(db *gorm.DB, lib *library, a *models.Album, sharepath string, additional []string, includeCover bool) (item, error) {
	if a == nil {
		return item{}, &accessError{kind: accessInvalid}
	}
	thumbnail, err := lib.readableAlbumThumbnail(a)
	if err != nil {
		return item{}, err
	}
	thumbnailStatus := "default"
	if thumbnail != nil {
		thumbnailStatus = "small,large"
	}
	name := a.Title
	if sharepath != "" {
		name = sharepath
		if i := strings.LastIndexByte(name, '/'); i >= 0 {
			name = name[i+1:]
		}
	}
	info := map[string]any{
		"sharepath":     sharepath,
		"name":          name,
		"title":         a.Title,
		"description":   "",
		"hits":          0,
		"type":          "private",
		"conversion":    true,
		"allow_comment": false,
		"allow_embed":   false,
	}
	add, err := buildAlbumAdditional(db, a, sharepath, thumbnail, additional)
	if err != nil {
		return item{}, err
	}
	it := item{
		ID:              encodeAlbumID(sharepath),
		Type:            "album",
		Info:            info,
		Additional:      add,
		ThumbnailStatus: thumbnailStatus,
	}
	if includeCover {
		it.Cover = &coverInfo{}
	}
	return it, nil
}

func buildAlbumAdditional(db *gorm.DB, a *models.Album, sharepath string, thumbnail *models.Media, additional []string) (any, error) {
	if len(additional) == 0 {
		return nil, nil
	}
	add := make(map[string]any)
	for _, key := range additional {
		switch key {
		case "album_permission":
			add["album_permission"] = map[string]any{"browse": true, "upload": false, "manage": false}
		case "album_sorting":
			add["album_sorting"] = map[string]any{"sort_by": "filename", "sort_direction": "asc", "has_preference_sort": false}
		case "album_createdate":
			add["album_createdate"] = a.CreatedAt.Unix()
		case "delete_permission":
			add["delete_permission"] = false
		case "file_location":
			add["file_location"] = sharepath
		case "item_count":
			var photoCount, videoCount int64
			if err := db.Model(&models.Media{}).Where("album_id = ? AND type = ?", a.ID, models.MediaTypePhoto).Count(&photoCount).Error; err != nil {
				return nil, err
			}
			if err := db.Model(&models.Media{}).Where("album_id = ? AND type = ?", a.ID, models.MediaTypeVideo).Count(&videoCount).Error; err != nil {
				return nil, err
			}
			add["item_count"] = map[string]any{"photo": photoCount, "video": videoCount}
		case "thumb_size":
			var preview, small, large thumbSize
			if thumbnail != nil {
				var cover models.Media
				if err := db.Preload("MediaURL").First(&cover, thumbnail.ID).Error; err != nil {
					return nil, err
				}
				preview, small, large = selectThumbSize(&cover)
			}
			add["thumb_size"] = thumbSizePayload(preview, small, large)
		}
	}
	if len(add) == 0 {
		return nil, nil
	}
	return add, nil
}
