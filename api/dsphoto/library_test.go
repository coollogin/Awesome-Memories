package dsphoto

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestLibraryVirtualTreeAndResolution(t *testing.T) {
	h, db := testHandler(t)
	alice := createTestUser(t, db, "alice", "pw", false)
	nestedOnly := createTestUser(t, db, "nested", "pw", false)
	admin := createTestUser(t, db, "admin", "pw", true)
	root := seedAlbum(t, db, "root", "/lib/root", nil, alice)
	child := seedAlbum(t, db, "2020", "/lib/root/2020", &root.ID, nil)
	secret := seedAlbum(t, db, "secret", "/lib/root/secret", &root.ID, nil)
	photo := seedMedia(t, db, child, "photo", "IMG 1.jpg", time.Unix(100, 0), nil)
	seedAlbum(t, db, "other", "/lib/other", nil, nil)

	lib, err := h.loadLibrary(alice)
	require.NoError(t, err)
	require.True(t, lib.single)
	require.Equal(t, "", lib.rootSharepath(0))
	require.Equal(t, "2020", mustAlbumSharepath(t, lib, &child))
	got, err := lib.resolveAlbum("2020", true)
	require.NoError(t, err)
	require.Equal(t, child.ID, got.ID)
	gotRoot, err := lib.resolveAlbum("", false)
	require.NoError(t, err)
	require.Equal(t, root.ID, gotRoot.ID)
	_, err = lib.resolveAlbum("secret", true) // владение наследуется от корня
	require.NoError(t, err)
	_, err = lib.resolveAlbum("other", true) // чужой/несуществующий путь не резолвится
	require.IsType(t, &accessError{}, err)
	gotMedia, err := lib.resolveMedia(decodedID{kind: idKindPhoto, sharepath: "2020", filename: "IMG 1.jpg"})
	require.NoError(t, err)
	require.Equal(t, photo.ID, gotMedia.ID)
	_, err = lib.resolveMedia(decodedID{kind: idKindVideo, sharepath: "2020", filename: "IMG 1.jpg"})
	require.Error(t, err)
	_, err = lib.resolveMedia(decodedID{kind: idKindPhoto, sharepath: "../root", filename: "IMG 1.jpg"})
	require.Error(t, err)
	_, err = lib.resolveMedia(decodedID{kind: idKindPhoto, sharepath: "secret", filename: "x.jpg"})
	require.Error(t, err)

	// пользователь только с вложенным альбомом: этот альбом становится неявным корнем
	require.NoError(t, db.Model(nestedOnly).Association("Albums").Append(&secret))
	nestedLib, err := h.loadLibrary(nestedOnly)
	require.NoError(t, err)
	require.True(t, nestedLib.single)
	require.Len(t, nestedLib.roots, 1)
	require.Equal(t, secret.ID, nestedLib.roots[0].album.ID)
	require.Equal(t, "", mustAlbumSharepath(t, nestedLib, &secret))
	nestedRoot, err := nestedLib.resolveAlbum("", false)
	require.NoError(t, err)
	require.Equal(t, secret.ID, nestedRoot.ID)
	_, err = nestedLib.resolveAlbum("root", true) // недоступный родитель не раскрывается
	require.IsType(t, &accessError{}, err)

	// админ видит все корни; коллизии меток и недопустимая метка
	seedAlbum(t, db, "same", "/lib/same1", nil, nil)
	seedAlbum(t, db, "same", "/lib/same2", nil, nil)
	bad := seedAlbum(t, db, "bad/title", "/lib/bad", nil, nil)
	adminLib, err := h.loadLibrary(admin)
	require.NoError(t, err)
	require.False(t, adminLib.single)
	labels := make([]string, len(adminLib.roots))
	for i, r := range adminLib.roots {
		labels[i] = r.label
	}
	require.Equal(t, []string{"root", "other", "same", "same (2)", fmt.Sprintf("album_%d", bad.ID)}, labels)
	require.Equal(t, "same (2)", mustAlbumSharepath(t, adminLib, &adminLib.roots[3].album))
	require.Equal(t, "album_"+fmt.Sprintf("%d", bad.ID), mustAlbumSharepath(t, adminLib, &bad))
}
