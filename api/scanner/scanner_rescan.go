package scanner

import (
	"fmt"
	"os"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/metadata"
	"github.com/photoview/photoview/api/scanner/media_type"
	"github.com/photoview/photoview/api/scanner/scanner_task"
)

type existingMediaState struct {
	media          *models.Media
	metadata       *models.MediaMetadata
	sidecarPresent *bool
}

type albumMediaEntry struct {
	media          *models.Media
	skipProcessing bool
}

func loadExistingAlbumMedia(ctx scanner_task.TaskContext) (map[string]*existingMediaState, error) {
	db := ctx.GetDB()
	albumID := ctx.GetAlbum().ID

	var mediaRows []*models.Media
	if err := db.Where("album_id = ?", albumID).Find(&mediaRows).Error; err != nil {
		return nil, fmt.Errorf("load album media: %w", err)
	}

	var urlRows []models.MediaURL
	if err := db.Table("media_urls").
		Select("media_urls.*").
		Joins("JOIN media ON media.id = media_urls.media_id").
		Where("media.album_id = ?", albumID).
		Find(&urlRows).Error; err != nil {
		return nil, fmt.Errorf("load album media urls: %w", err)
	}
	urlsByMedia := make(map[int][]models.MediaURL, len(mediaRows))
	for _, url := range urlRows {
		urlsByMedia[url.MediaID] = append(urlsByMedia[url.MediaID], url)
	}

	var metadataRows []models.MediaMetadata
	if err := db.Table("media_metadata").
		Select("media_metadata.*").
		Joins("JOIN media ON media.id = media_metadata.media_id").
		Where("media.album_id = ?", albumID).
		Find(&metadataRows).Error; err != nil {
		return nil, fmt.Errorf("load album metadata: %w", err)
	}
	metadataByMedia := make(map[int]*models.MediaMetadata, len(metadataRows))
	for i := range metadataRows {
		metadataByMedia[metadataRows[i].MediaID] = &metadataRows[i]
	}

	var sidecarRows []struct {
		MediaID int
		Present bool
	}
	if err := db.Table("media_metadata_sources").
		Select("media_metadata_sources.media_id, media_metadata_sources.present").
		Joins("JOIN media ON media.id = media_metadata_sources.media_id").
		Where("media.album_id = ? AND media_metadata_sources.source = ?", albumID, models.MetadataSourceSidecarXMP).
		Scan(&sidecarRows).Error; err != nil {
		return nil, fmt.Errorf("load album metadata sources: %w", err)
	}
	sidecarPresentByMedia := make(map[int]bool, len(sidecarRows))
	for _, row := range sidecarRows {
		sidecarPresentByMedia[row.MediaID] = row.Present
	}

	states := make(map[string]*existingMediaState, len(mediaRows))
	for _, media := range mediaRows {
		urls := urlsByMedia[media.ID]
		for i := range urls {
			urls[i].Media = media
		}
		media.MediaURL = urls

		if media.PathHash == "" {
			media.PathHash = models.MD5Hash(media.Path)
		}

		state := &existingMediaState{
			media:    media,
			metadata: metadataByMedia[media.ID],
		}
		if present, ok := sidecarPresentByMedia[media.ID]; ok {
			presentCopy := present
			state.sidecarPresent = &presentCopy
		}
		states[media.PathHash] = state
	}

	return states, nil
}

func storedMediaType(media *models.Media) media_type.MediaType {
	original := mediaURLByPurpose(media, models.MediaOriginal)
	if media.Type == models.MediaTypeVideo {
		if original != nil {
			contentType := media_type.ParseMediaType(original.ContentType)
			if contentType.IsVideo() {
				return contentType
			}
			return media_type.TypeUnknown
		}
		if mediaURLByPurpose(media, models.VideoWeb) != nil {
			return media_type.TypeVideo
		}
		return media_type.TypeUnknown
	}

	if media.Type == models.MediaTypePhoto && original != nil {
		contentType := media_type.ParseMediaType(original.ContentType)
		if contentType.IsImage() {
			return contentType
		}
	}

	return media_type.TypeUnknown
}

func mediaURLByPurpose(media *models.Media, purpose models.MediaPurpose) *models.MediaURL {
	for i := range media.MediaURL {
		if media.MediaURL[i].Purpose == purpose {
			return &media.MediaURL[i]
		}
	}
	return nil
}

func mediaCacheFileExists(url *models.MediaURL) bool {
	if url == nil {
		return false
	}
	cachePath, err := url.CachedPath()
	if err != nil {
		return false
	}
	_, err = os.Stat(cachePath)
	return err == nil
}

func mediaReadyForSkip(media *models.Media, contentType media_type.MediaType) bool {
	if media.Blurhash == nil || !contentType.IsSupported() {
		return false
	}

	switch media.Type {
	case models.MediaTypePhoto:
		if mediaURLByPurpose(media, models.MediaOriginal) == nil {
			return false
		}
		thumbnail := mediaURLByPurpose(media, models.PhotoThumbnail)
		if !mediaCacheFileExists(thumbnail) {
			return false
		}
		if !contentType.IsWebCompatible() && !mediaCacheFileExists(mediaURLByPurpose(media, models.PhotoHighRes)) {
			return false
		}
		return true

	case models.MediaTypeVideo:
		if !mediaCacheFileExists(mediaURLByPurpose(media, models.VideoThumbnail)) {
			return false
		}
		if contentType.IsWebCompatible() {
			return mediaURLByPurpose(media, models.MediaOriginal) != nil
		}
		return mediaCacheFileExists(mediaURLByPurpose(media, models.VideoWeb))

	default:
		return false
	}
}

func metadataSourcesMatch(state *existingMediaState, fingerprints metadata.SourceFingerprints, fileInfo os.FileInfo) bool {
	meta := state.metadata
	if meta == nil || meta.LastImportedAt == nil || meta.SyncStatus == models.MetadataSyncWriteFailed {
		return false
	}

	if meta.MediaFingerprint != "" || meta.SidecarFingerprint != "" {
		return meta.MediaFingerprint == fingerprints.Media && meta.SidecarFingerprint == fingerprints.Sidecar
	}

	if meta.LastCheckedAt == nil || state.sidecarPresent == nil {
		return false
	}
	checkedAt := *meta.LastCheckedAt
	if fileInfo.ModTime().After(checkedAt) {
		return false
	}
	if fingerprints.SidecarPresent != *state.sidecarPresent {
		return false
	}
	if fingerprints.SidecarPresent && fingerprints.SidecarModTime.After(checkedAt) {
		return false
	}
	return true
}

func mediaFileMatchesMetadata(state *existingMediaState, fingerprints metadata.SourceFingerprints, fileInfo os.FileInfo) bool {
	meta := state.metadata
	if meta == nil {
		return false
	}
	if meta.MediaFingerprint != "" {
		return meta.MediaFingerprint == fingerprints.Media
	}
	if meta.LastCheckedAt == nil {
		return false
	}
	return !fileInfo.ModTime().After(*meta.LastCheckedAt)
}

func mediaSidecarReady(media *models.Media, meta *models.MediaMetadata, contentType media_type.MediaType) bool {
	if media.Type != models.MediaTypePhoto || contentType.IsWebCompatible() {
		return true
	}
	if meta == nil {
		return false
	}

	if meta.SidecarFingerprint == "" {
		return media.SideCarHash == nil && media.SideCarPath == nil
	}

	sidecarPath := media.Path + ".xmp"
	return media.SideCarHash != nil && *media.SideCarHash == meta.SidecarFingerprint &&
		media.SideCarPath != nil && *media.SideCarPath == sidecarPath
}

func mediaUnchangedForSkip(state *existingMediaState, fingerprints metadata.SourceFingerprints, fileInfo os.FileInfo, contentType media_type.MediaType) bool {
	if !metadataSourcesMatch(state, fingerprints, fileInfo) {
		return false
	}
	if !mediaSidecarReady(state.media, state.metadata, contentType) {
		return false
	}
	return mediaReadyForSkip(state.media, contentType)
}
