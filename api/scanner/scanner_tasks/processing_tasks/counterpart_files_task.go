package processing_tasks

import (
	"fmt"
	"io/fs"

	"github.com/photoview/photoview/api/scanner/media_encoding"
	"github.com/photoview/photoview/api/scanner/media_type"
	"github.com/photoview/photoview/api/scanner/scanner_cache"
	"github.com/photoview/photoview/api/scanner/scanner_task"
	"github.com/photoview/photoview/api/utils"
)

type CounterpartFilesTask struct {
	scanner_task.ScannerTaskBase
}

func (t CounterpartFilesTask) MediaFound(ctx scanner_task.TaskContext, fileInfo fs.FileInfo, mediaPath string) (skip bool, err error) {
	cache := ctx.GetCache()
	fileType := lookupMediaType(cache, mediaPath)

	if !fileType.IsSupported() {
		return true, nil
	}

	if utils.EnvDisableRawProcessing.GetBool() {
		if !fileType.IsWebCompatible() {
			return true, nil
		}

		// Don't skip the JPEGs if raw processing is disabled. Treat them as standalone files.
		return false, nil
	}

	if fileType.IsWebCompatible() {
		_, existed := findRawCounterpart(cache, mediaPath)
		if existed {
			return true, nil
		}
	}

	return false, nil
}

func (t CounterpartFilesTask) BeforeProcessMedia(ctx scanner_task.TaskContext, mediaData *media_encoding.EncodeMediaData) (scanner_task.TaskContext, error) {

	mediaType := ctx.GetCache().GetMediaType(mediaData.Media.Path)
	if mediaType == media_type.TypeUnknown {
		return ctx, fmt.Errorf("scan for counterpart file %s failed: media type is %s", mediaData.Media.Path, mediaType)
	}

	if mediaType.IsWebCompatible() {
		return ctx, nil
	}

	cache := ctx.GetCache()
	lookup := func(filename string) media_type.MediaType {
		return lookupMediaType(cache, filename)
	}
	var counterpartFile string
	var ok bool
	if cache == nil {
		counterpartFile, ok = media_type.FindWebCounterpartWithLookup(mediaData.Media.Path, lookup)
	} else {
		counterpartFile, ok = media_type.FindWebCounterpartInFiles(mediaData.Media.Path, cache.CounterpartCandidates(mediaData.Media.Path), lookup)
	}
	if !ok {
		return ctx, nil
	}

	mediaData.CounterpartPath = &counterpartFile

	return ctx, nil
}

func lookupMediaType(cache *scanner_cache.AlbumScannerCache, mediaPath string) media_type.MediaType {
	if cache == nil {
		return media_type.GetMediaType(mediaPath)
	}
	return cache.GetMediaType(mediaPath)
}

func findRawCounterpart(cache *scanner_cache.AlbumScannerCache, mediaPath string) (string, bool) {
	lookup := func(filename string) media_type.MediaType {
		return lookupMediaType(cache, filename)
	}
	if cache == nil {
		return media_type.FindRawCounterpartWithLookup(mediaPath, lookup)
	}
	return media_type.FindRawCounterpartInFiles(mediaPath, cache.CounterpartCandidates(mediaPath), lookup)
}
