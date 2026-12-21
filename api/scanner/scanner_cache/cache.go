package scanner_cache

import (
	"log"
	"os"
	"path"
	"strings"
	"sync"

	"github.com/photoview/photoview/api/scanner/media_type"
)

type AlbumScannerCache struct {
	path_contains_photos map[string]bool
	photo_types          map[string]media_type.MediaType
	ignore_data          map[string][]string
	counterpart_stems    map[string]map[string][]string
	mutex                sync.Mutex
}

func MakeAlbumCache() *AlbumScannerCache {
	return &AlbumScannerCache{
		path_contains_photos: make(map[string]bool),
		photo_types:          make(map[string]media_type.MediaType),
		ignore_data:          make(map[string][]string),
		counterpart_stems:    make(map[string]map[string][]string),
	}
}

// Insert single album directory in cache
func (c *AlbumScannerCache) InsertAlbumPath(path string, containsPhoto bool) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.path_contains_photos[path] = containsPhoto
}

// Insert album path and all parent directories up to the given root directory in cache
func (c *AlbumScannerCache) InsertAlbumPaths(endPath string, root string, containsPhoto bool) {
	currPath := path.Clean(endPath)
	rootPath := path.Clean(root)

	c.mutex.Lock()
	defer c.mutex.Unlock()

	for currPath != rootPath || currPath == "." {

		c.path_contains_photos[currPath] = containsPhoto

		currPath = path.Dir(currPath)
	}
}

func (c *AlbumScannerCache) AlbumContainsPhotos(path string) *bool {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	contains_photo, found := c.path_contains_photos[path]
	if found {
		// log.Printf("Album cache hit: %s\n", path)
		return &contains_photo
	}

	return nil
}

// func (c *AlbumScannerCache) InsertPhotoType(path string, content_type MediaType) {
// 	c.mutex.Lock()
// 	defer c.mutex.Unlock()

// 	(c.photo_types)[path] = content_type
// }

func (c *AlbumScannerCache) GetMediaType(path string) media_type.MediaType {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	result, found := c.photo_types[path]
	if found {
		return result
	}

	mediaType := media_type.GetMediaType(path)
	if mediaType == media_type.TypeUnknown {
		return mediaType
	}

	c.photo_types[path] = mediaType

	return mediaType
}

// InsertMediaType stores an already known media type so rescanning indexed
// media does not need to probe it with ExifTool again.
func (c *AlbumScannerCache) InsertMediaType(mediaPath string, mediaType media_type.MediaType) {
	if mediaType == media_type.TypeUnknown {
		return
	}

	c.mutex.Lock()
	defer c.mutex.Unlock()

	c.photo_types[mediaPath] = mediaType
}

// CounterpartCandidates returns files in the same directory that share the
// counterpart filename stem, indexed once per directory per scan.
func (c *AlbumScannerCache) CounterpartCandidates(mediaPath string) []string {
	dir := path.Dir(mediaPath)
	base := path.Base(mediaPath)
	stem := strings.TrimSuffix(base, path.Ext(base))

	index := c.directoryStemIndex(dir)
	if index == nil {
		return nil
	}
	return index[stem]
}

func (c *AlbumScannerCache) directoryStemIndex(dir string) map[string][]string {
	c.mutex.Lock()
	index, found := c.counterpart_stems[dir]
	c.mutex.Unlock()
	if found {
		return index
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	built := make(map[string][]string)
	for _, entry := range entries {
		name := entry.Name()
		if strings.EqualFold(path.Ext(name), ".xmp") {
			continue
		}
		fullPath := path.Join(dir, name)
		for i := 1; i < len(name); i++ {
			if name[i] == '.' {
				stem := name[:i]
				built[stem] = append(built[stem], fullPath)
			}
		}
	}

	c.mutex.Lock()
	defer c.mutex.Unlock()
	if existing, ok := c.counterpart_stems[dir]; ok {
		return existing
	}
	if c.counterpart_stems == nil {
		c.counterpart_stems = make(map[string]map[string][]string)
	}
	c.counterpart_stems[dir] = built
	return built
}

func (c *AlbumScannerCache) GetAlbumIgnore(path string) *[]string {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	ignore_data, found := c.ignore_data[path]
	if found {
		return &ignore_data
	}

	return nil
}

func (c *AlbumScannerCache) InsertAlbumIgnore(path string, ignoreData []string) {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	c.ignore_data[path] = ignoreData
}

func (c *AlbumScannerCache) IsPathMedia(mediaPath string) bool {
	// Ignore hidden files
	if path.Base(mediaPath)[0:1] == "." {
		return false
	}

	mediaType := c.GetMediaType(mediaPath)

	if !mediaType.IsSupported() {
		log.Printf("Unsupported media type %q for file: %s\n", mediaType, mediaPath)
		return false
	}

	// Make sure file isn't empty
	fileStats, err := os.Stat(mediaPath)
	if err != nil || fileStats.Size() == 0 {
		return false
	}

	return true
}
