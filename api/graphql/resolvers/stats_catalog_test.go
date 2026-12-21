package resolvers

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/stretchr/testify/require"
)

func writeCatalogTestFile(t *testing.T, root, rel string) {
	t.Helper()
	p := filepath.Join(root, rel)
	require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
	require.NoError(t, os.WriteFile(p, []byte("x"), 0o644))
}

func TestCountCatalogMediaFilesByExtension(t *testing.T) {
	root := t.TempDir()

	writeCatalogTestFile(t, root, "photo.jpg")
	writeCatalogTestFile(t, root, "clip.MP4")
	writeCatalogTestFile(t, root, "nested/pic.HEIC")
	writeCatalogTestFile(t, root, "raw/shot.CR3")
	writeCatalogTestFile(t, root, "notes.txt")
	writeCatalogTestFile(t, root, "photo.xmp")
	writeCatalogTestFile(t, root, "Thumbs.db")
	writeCatalogTestFile(t, root, "@eaDir/thumb.jpg")
	writeCatalogTestFile(t, root, "#recycle/old.jpg")

	require.Equal(t, 4, countCatalogMediaFiles([]string{root}))
}

func TestCountCatalogMediaFilesDeduplicatesNestedRoots(t *testing.T) {
	root := t.TempDir()

	writeCatalogTestFile(t, root, "one.jpg")
	writeCatalogTestFile(t, root, "nested/two.mp4")

	require.Equal(t, 2, countCatalogMediaFiles([]string{
		root,
		filepath.Join(root, "nested"),
		root,
	}))
}

func TestCountCatalogMediaFilesHonorsPhotoviewIgnore(t *testing.T) {
	root := t.TempDir()

	writeCatalogTestFile(t, root, "keep.jpg")
	writeCatalogTestFile(t, root, "private/secret.jpg")
	require.NoError(t, os.WriteFile(
		filepath.Join(root, ".photoviewignore"),
		[]byte("private/\n"),
		0o644,
	))

	require.Equal(t, 1, countCatalogMediaFiles([]string{root}))
}

func TestLibraryCatalogEstimateGraphQL(t *testing.T) {
	f := setupACLGroupResolvers(t)
	db := f.resolver.database
	_, adminCtx := aclGroupUser(t, f, "catalog_admin", true)
	_, aliceCtx := aclGroupUser(t, f, "catalog_alice", false)

	root := t.TempDir()
	writeCatalogTestFile(t, root, "one.jpg")
	writeCatalogTestFile(t, root, "two.mp4")
	writeCatalogTestFile(t, root, "notes.txt")
	require.NoError(t, db.Create(&models.Album{Title: "catalog", Path: root}).Error)

	count, err := f.query.LibraryCatalogEstimate(adminCtx)
	require.NoError(t, err)
	require.Equal(t, 2, count)

	_, err = f.query.LibraryCatalogEstimate(aliceCtx)
	require.Error(t, err)
	_, err = f.query.LibraryCatalogEstimate(context.Background())
	require.Error(t, err)
}
