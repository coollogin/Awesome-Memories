package dsphoto

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDecodeIDRejectsMalformed(t *testing.T) {
	valid := encodeMediaID(idKindPhoto, "2020/trip", "a b.jpg")
	d, err := decodeID(valid)
	require.NoError(t, err)
	require.Equal(t, decodedID{kind: idKindPhoto, sharepath: "2020/trip", filename: "a b.jpg"}, d)
	require.Equal(t, "album_32303230", encodeAlbumID("2020"))
	require.Equal(t, "photo_32303230_6120622e6a7067", encodeMediaID(idKindPhoto, "2020", "a b.jpg"))
	require.Equal(t, "photo__612e6a7067", encodeMediaID(idKindPhoto, "", "a.jpg"))
	require.ErrorIs(t, func() error { _, err := decodeID("album_"); return err }(), errInvalidID)

	invalid := []string{
		"", "album_", "album_zz", "album_2", "photo__", "photo_" + hexOf("a") + "_",
		"photo_" + hexOf("a") + "_" + hexOf("b") + "_extra", "album_" + hexOf("../x"),
		"album_" + hexOf("/abs"), "album_" + hexOf("a//b"), "album_" + hexOf("a/./b"),
		"album_" + hexOf("a/../b"), "album_" + hexOf(`a\b`), "album_" + hexOf("a\x00b"),
		"album_" + hexOf("a/"), "album_" + hexOf("/a"), "photo_" + hexOf("a") + "_" + hexOf(".."),
		"photo_" + hexOf("a") + "_" + hexOf("b/c"), "album_" + hexOf("a") + "0",
		"album_" + strings.Repeat("61", 4097), "album_" + hexOf("\xff"),
	}
	for _, raw := range invalid {
		_, err := decodeID(raw)
		require.ErrorIsf(t, err, errInvalidID, "id=%q", raw)
	}
}
