package resolvers

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	ignore "github.com/sabhiram/go-gitignore"
)

var catalogPhotoExtensions = map[string]struct{}{
	"jpg": {}, "jpeg": {}, "png": {}, "gif": {}, "bmp": {}, "webp": {},
	"tif": {}, "tiff": {}, "heic": {}, "heif": {}, "avif": {}, "jxl": {},
	"jp2": {}, "j2k": {}, "dng": {}, "cr2": {}, "cr3": {}, "nef": {},
	"arw": {}, "raf": {}, "orf": {}, "rw2": {}, "srw": {}, "pef": {},
}

var catalogVideoExtensions = map[string]struct{}{
	"mp4": {}, "mov": {}, "avi": {}, "mkv": {}, "webm": {}, "m4v": {},
	"mpg": {}, "mpeg": {}, "wmv": {}, "3gp": {}, "mts": {}, "m2ts": {},
}

// NAS thumbnail and recycle folders would otherwise dominate the count.
var catalogSkippedDirNames = map[string]struct{}{
	"@eadir": {}, "#recycle": {}, "@recycle": {}, ".@__thumb": {},
}

const catalogEstimateTTL = 5 * time.Minute

var catalogEstimateCache struct {
	mu         sync.Mutex
	rootsKey   string
	value      int
	computedAt time.Time
}

// cachedCatalogMediaEstimate paces filesystem walks: the count only changes
// when files on disk change, so a fresh result within the TTL is reused.
func cachedCatalogMediaEstimate(roots []string) int {
	key := strings.Join(uniqueCatalogRoots(roots), "\n")

	catalogEstimateCache.mu.Lock()
	defer catalogEstimateCache.mu.Unlock()

	if catalogEstimateCache.rootsKey == key &&
		time.Since(catalogEstimateCache.computedAt) < catalogEstimateTTL {
		return catalogEstimateCache.value
	}

	value := countCatalogMediaFiles(roots)
	catalogEstimateCache.rootsKey = key
	catalogEstimateCache.value = value
	catalogEstimateCache.computedAt = time.Now()
	return value
}

// countCatalogMediaFiles counts photo and video files by extension without
// opening them, so large libraries can be estimated quickly.
func countCatalogMediaFiles(roots []string) int {
	total := 0
	for _, root := range uniqueCatalogRoots(roots) {
		total += countCatalogMediaInRoot(root)
	}
	return total
}

// uniqueCatalogRoots drops duplicate and nested roots so a file is never
// counted twice when album roots overlap.
func uniqueCatalogRoots(roots []string) []string {
	sorted := make([]string, 0, len(roots))
	for _, root := range roots {
		root = filepath.Clean(root)
		if root == "" || root == "." {
			continue
		}
		sorted = append(sorted, root)
	}
	sort.Strings(sorted)

	unique := make([]string, 0, len(sorted))
	for _, root := range sorted {
		if len(unique) > 0 && unique[len(unique)-1] == root {
			continue
		}
		nested := false
		for _, outer := range unique {
			if strings.HasPrefix(root, outer+string(os.PathSeparator)) {
				nested = true
				break
			}
		}
		if !nested {
			unique = append(unique, root)
		}
	}
	return unique
}

func countCatalogMediaInRoot(root string) int {
	var ignoreLines []string
	var matcher *ignore.GitIgnore

	count := 0
	_ = filepath.WalkDir(root, func(p string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}

		if entry.IsDir() {
			if p != root {
				if _, skipped := catalogSkippedDirNames[strings.ToLower(entry.Name())]; skipped {
					return fs.SkipDir
				}
			}

			if lines := readCatalogIgnoreFile(p); len(lines) > 0 {
				ignoreLines = append(ignoreLines, lines...)
				matcher = ignore.CompileIgnoreLines(ignoreLines...)
			}
			if matcher != nil && matcher.MatchesPath(p+string(os.PathSeparator)) {
				return fs.SkipDir
			}
			return nil
		}

		if matcher != nil && matcher.MatchesPath(p) {
			return nil
		}
		if isCatalogMediaExtension(filepath.Ext(entry.Name())) {
			count++
		}
		return nil
	})
	return count
}

func isCatalogMediaExtension(ext string) bool {
	ext = strings.ToLower(strings.TrimPrefix(ext, "."))
	if ext == "" {
		return false
	}
	if _, ok := catalogPhotoExtensions[ext]; ok {
		return true
	}
	_, ok := catalogVideoExtensions[ext]
	return ok
}

func readCatalogIgnoreFile(dir string) []string {
	file, err := os.Open(filepath.Join(dir, ".photoviewignore"))
	if err != nil {
		return nil
	}
	defer file.Close()

	var lines []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		if line := strings.TrimSpace(scanner.Text()); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}
