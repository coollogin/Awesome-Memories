package scanner

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/log"
	"github.com/photoview/photoview/api/metadata"
	"github.com/photoview/photoview/api/scanner/media_encoding"
	"github.com/photoview/photoview/api/scanner/media_type"
	"github.com/photoview/photoview/api/scanner/scanner_task"
	"github.com/photoview/photoview/api/scanner/scanner_tasks"
	"github.com/photoview/photoview/api/scanner/scanner_utils"
	"github.com/photoview/photoview/api/utils"
	"github.com/pkg/errors"
	"gorm.io/gorm"
)

func NewRootAlbum(db *gorm.DB, rootPath string, owner *models.User) (*models.Album, error) {
	rootPath = filepath.Clean(rootPath)

	if !ValidRootPath(rootPath) {
		return nil, ErrorInvalidRootPath
	}

	if !path.IsAbs(rootPath) {
		wd, err := os.Getwd()
		if err != nil {
			return nil, err
		}

		rootPath = path.Join(wd, rootPath)
	}

	owners := []models.User{
		*owner,
	}

	var matchedAlbums []models.Album
	if err := db.Where("path_hash = ?", models.MD5Hash(rootPath)).Find(&matchedAlbums).Error; err != nil {
		return nil, err
	}

	if len(matchedAlbums) > 0 {
		album := matchedAlbums[0]

		var matchedUserAlbumCount int64
		if err := db.Table("user_albums").Where("user_id = ?", owner.ID).Where("album_id = ?", album.ID).Count(&matchedUserAlbumCount).Error; err != nil {
			return nil, err
		}

		if matchedUserAlbumCount > 0 {
			return nil, errors.New(fmt.Sprintf("user already owns a path containing this path: %s", rootPath))
		}

		if err := db.Model(&owner).Association("Albums").Append(&album); err != nil {
			return nil, errors.Wrap(err, "add owner to already existing album")
		}

		return &album, nil
	} else {
		album := models.Album{
			Title:  path.Base(rootPath),
			Path:   rootPath,
			Owners: owners,
		}

		if err := db.Create(&album).Error; err != nil {
			return nil, err
		}

		return &album, nil
	}
}

var ErrorInvalidRootPath = errors.New("invalid root path")

func ValidRootPath(rootPath string) bool {
	resolvedPath, err := filepath.EvalSymlinks(rootPath)
	if err != nil {
		log.Warn(nil, "invalid root path", "root_path", rootPath, "error", err)
		return false
	}

	// Confirm the resolved path is actually a directory, not a file.
	info, err := os.Stat(resolvedPath)
	if err != nil {
		log.Warn(nil, "invalid root path after symlink resolution",
			"root_path", rootPath, "resolved_path", resolvedPath, "error", err)
		return false
	}
	if !info.IsDir() {
		log.Warn(nil, "root path is not a directory", "root_path", rootPath)
		return false
	}

	return true
}

func ScanAlbum(ctx scanner_task.TaskContext) error {
	newCtx, err := scanner_tasks.Tasks.BeforeScanAlbum(ctx)
	if err != nil {
		return errors.Wrapf(err, "before scan album (%s)", ctx.GetAlbum().Path)
	}
	ctx = newCtx

	// Scan for photos
	albumEntries, err := findMediaForAlbum(ctx)
	if err != nil {
		return errors.Wrapf(err, "find media for album (%s): %s", ctx.GetAlbum().Path, err)
	}

	progress := scanner_task.GetScanProgress(ctx)
	progress.BeginPhase(scanner_task.ScanFilePhaseProcessing, len(albumEntries))

	albumMedia := make([]*models.Media, 0, len(albumEntries))
	for _, entry := range albumEntries {
		albumMedia = append(albumMedia, entry.media)
	}

	changedMedia := make([]*models.Media, 0)
	for i, entry := range albumEntries {
		if entry.skipProcessing {
			progress.Advance()
			continue
		}

		contentType := ctx.GetCache().GetMediaType(entry.media.Path)
		mediaData := media_encoding.NewEncodeMediaDataWithType(entry.media, contentType)

		if err := scanMedia(ctx, entry.media, &mediaData, i, len(albumEntries)); err != nil {
			scanner_utils.ScannerError(ctx, "Error scanning media for album (%d) file (%s): %s\n", ctx.GetAlbum().ID, entry.media.Path, err)
		}

		progress.Advance()
	}

	if err := scanner_tasks.Tasks.AfterScanAlbum(ctx, changedMedia, albumMedia); err != nil {
		return errors.Wrap(err, "after scan album")
	}

	return nil
}

func findMediaForAlbum(ctx scanner_task.TaskContext) ([]albumMediaEntry, error) {

	albumMedia := make([]albumMediaEntry, 0)

	existingMedia, err := loadExistingAlbumMedia(ctx)
	if err != nil {
		return nil, err
	}

	dirContent, err := os.ReadDir(ctx.GetAlbum().Path)
	if err != nil {
		return nil, err
	}

	progress := scanner_task.GetScanProgress(ctx)
	checkTotal := 0
	for _, item := range dirContent {
		if item.IsDir() || strings.EqualFold(path.Ext(item.Name()), ".xmp") {
			continue
		}
		checkTotal++
	}
	progress.BeginPhase(scanner_task.ScanFilePhaseChecking, checkTotal)

	for _, item := range dirContent {
		if item.IsDir() || strings.EqualFold(path.Ext(item.Name()), ".xmp") {
			continue
		}
		mediaPath := path.Join(ctx.GetAlbum().Path, item.Name())
		log.Debug(ctx, "Check the media", "media_path", mediaPath)

		isDirSymlink, err := utils.IsDirSymlink(mediaPath)
		if err != nil {
			log.Warn(ctx, "Cannot detect whether the path is symlink to a directory. Pretending it is not", "media_path", mediaPath)
			isDirSymlink = false
		}

		if isDirSymlink {
			progress.Advance()
			continue
		}

		cache := ctx.GetCache()
		existingState := existingMedia[models.MD5Hash(mediaPath)]
		var itemInfo os.FileInfo
		var fingerprints metadata.SourceFingerprints
		var fingerprintErr error
		if existingState != nil {
			itemInfo, err = item.Info()
			if err != nil {
				return nil, err
			}
			fingerprints, fingerprintErr = metadata.ReadSourceFingerprints(mediaPath, itemInfo)
			if fingerprintErr != nil {
				log.Warn(ctx, "Cannot read media fingerprints", "media_path", mediaPath, "error", fingerprintErr)
			} else if mediaFileMatchesMetadata(existingState, fingerprints, itemInfo) {
				if mediaType := storedMediaType(existingState.media); mediaType != media_type.TypeUnknown {
					cache.InsertMediaType(mediaPath, mediaType)
				}
			}
		}

		if !cache.IsPathMedia(mediaPath) {
			progress.Advance()
			continue
		}
		if itemInfo == nil {
			itemInfo, err = item.Info()
			if err != nil {
				return nil, err
			}
		}

		skip, err := scanner_tasks.Tasks.MediaFound(ctx, itemInfo, mediaPath)
		if err != nil {
			return nil, err
		}
		if skip {
			progress.Advance()
			continue
		}

		if existingState != nil && fingerprintErr == nil {
			storedType := storedMediaType(existingState.media)
			if storedType != media_type.TypeUnknown && mediaUnchangedForSkip(existingState, fingerprints, itemInfo, storedType) {
				albumMedia = append(albumMedia, albumMediaEntry{
					media:          existingState.media,
					skipProcessing: true,
				})
				progress.Advance()
				continue
			}
		}

		err = ctx.DatabaseTransaction(func(ctx scanner_task.TaskContext) error {
			media, isNewMedia, err := ScanMedia(ctx.GetDB(), mediaPath, ctx.GetAlbum().ID, ctx.GetCache())
			if err != nil {
				return errors.Wrapf(err, "scanning media error (%s)", mediaPath)
			}

			if err = scanner_tasks.Tasks.AfterMediaFound(ctx, media, isNewMedia); err != nil {
				return err
			}

			albumMedia = append(albumMedia, albumMediaEntry{
				media: media,
			})

			return nil
		})

		if err != nil {
			scanner_utils.ScannerError(ctx, "Error scanning media for album (%d): %s\n", ctx.GetAlbum().ID, err)
			progress.Advance()
			continue
		}

		progress.Advance()
	}

	return albumMedia, nil
}

func processMedia(ctx scanner_task.TaskContext, mediaData *media_encoding.EncodeMediaData) ([]*models.MediaURL, error) {

	// Make sure media cache directory exists
	mediaCachePath, err := mediaData.Media.CachePath()
	if err != nil {
		return []*models.MediaURL{}, errors.Wrap(err, "cache directory error")
	}

	return scanner_tasks.Tasks.ProcessMedia(ctx, mediaData, mediaCachePath)
}
