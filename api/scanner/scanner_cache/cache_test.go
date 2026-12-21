package scanner_cache

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCounterpartCandidatesIndexesDirectoryOnce(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{
		"photo.jpg",
		"photo.CR3",
		"photo.xmp",
		"photo.tar.gz",
		"photo.tar.xmp",
		"other.jpg",
		"noext",
	} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), nil, 0o600))
	}

	cache := MakeAlbumCache()

	require.ElementsMatch(t, []string{
		filepath.Join(dir, "photo.jpg"),
		filepath.Join(dir, "photo.CR3"),
		filepath.Join(dir, "photo.tar.gz"),
	}, cache.CounterpartCandidates(filepath.Join(dir, "photo.jpg")))

	require.ElementsMatch(t, []string{
		filepath.Join(dir, "photo.tar.gz"),
	}, cache.CounterpartCandidates(filepath.Join(dir, "photo.tar.gz")))

	require.Empty(t, cache.CounterpartCandidates(filepath.Join(dir, "noext")))
}
