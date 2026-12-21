package media_type

import (
	"path"
	"path/filepath"
	"strings"
)

// FindWebCounterpart returns the filename if the file `imagePath` has a counterpart file competible with the browser.
func FindWebCounterpart(imagePath string) (string, bool) {
	return FindWebCounterpartWithLookup(imagePath, GetMediaType)
}

func FindWebCounterpartWithLookup(imagePath string, lookup func(string) MediaType) (string, bool) {
	return findCounterpart(imagePath, func(filename string) bool {
		mt := lookup(filename)
		return mt.IsImage() && mt.IsWebCompatible()
	})
}

func FindWebCounterpartInFiles(imagePath string, files []string, lookup func(string) MediaType) (string, bool) {
	return findCounterpartInFiles(imagePath, files, func(filename string) bool {
		mt := lookup(filename)
		return mt.IsImage() && mt.IsWebCompatible()
	})
}

// FindRawCounterpart returns the filename if the file `imagePath` has a counterpart file which needs to be processed before showing in the browser.
func FindRawCounterpart(imagePath string) (string, bool) {
	return FindRawCounterpartWithLookup(imagePath, GetMediaType)
}

func FindRawCounterpartWithLookup(imagePath string, lookup func(string) MediaType) (string, bool) {
	return findCounterpart(imagePath, func(filename string) bool {
		mt := lookup(filename)
		return mt.IsImage() && !mt.IsWebCompatible()
	})
}

func FindRawCounterpartInFiles(imagePath string, files []string, lookup func(string) MediaType) (string, bool) {
	return findCounterpartInFiles(imagePath, files, func(filename string) bool {
		mt := lookup(filename)
		return mt.IsImage() && !mt.IsWebCompatible()
	})
}

func findCounterpart(filename string, acceptFn func(filepath string) bool) (string, bool) {
	ext := path.Ext(filename)
	filenamePattern := strings.TrimSuffix(filename, ext) + ".*"

	filenames, err := filepath.Glob(filenamePattern)
	if err != nil {
		return "", false
	}

	return findCounterpartInFiles(filename, filenames, acceptFn)
}

func findCounterpartInFiles(filename string, filenames []string, acceptFn func(filepath string) bool) (string, bool) {
	for _, f := range filenames {
		if f == filename {
			continue
		}

		if acceptFn(f) {
			return f, true
		}
	}

	return "", false
}
