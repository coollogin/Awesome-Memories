package dsphoto

import (
	"testing"
	"time"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/stretchr/testify/require"
)

func TestBuildMediaItemAndAdditional(t *testing.T) {
	h, db := testHandler(t)
	user := createTestUser(t, db, "alice", "pw", false)
	album := seedAlbum(t, db, "2020", "/lib/2020", nil, user)
	exifTime := time.Date(2020, 5, 1, 12, 0, 0, 0, time.UTC)
	media := seedMedia(t, db, album, "photo", "IMG.jpg", time.Unix(1500000000, 0), &models.MediaEXIF{
		Description: ptr("desc"), Camera: ptr("iPhone"), Maker: ptr("Apple"), Lens: ptr("lens"),
		DateShot: &exifTime, Exposure: ptr(0.01), Aperture: ptr(2.8), Iso: ptr(int64(320)),
		FocalLength: ptr(3.8), Flash: ptr(int64(16)), GPSLatitude: ptr(37.9), GPSLongitude: ptr(-122.5),
	})
	require.NoError(t, db.Model(&media).Update("created_at", exifTime).Error)
	seedMediaURL(t, db, &media, models.MediaOriginal, "orig.jpg", 4000, 3000, 1234)
	seedMediaURL(t, db, &media, models.PhotoThumbnail, "thumb.jpg", 320, 240, 100)
	seedMediaURL(t, db, &media, models.PhotoHighRes, "high.jpg", 1280, 960, 300)
	lib, err := h.loadLibrary(user)
	require.NoError(t, err)
	share := mustAlbumSharepath(t, lib, &album)
	require.NoError(t, db.Preload("MediaURL").Preload("Exif").Preload("VideoMetadata").Find(&media, media.ID).Error)

	it := buildMediaItem(lib, &media, share, parseAdditional("photo_exif, thumb_size, video_codec, unknown, photo_exif"), ptr(2))
	require.Equal(t, encodeMediaID(idKindPhoto, share, "IMG.jpg"), it.ID)
	require.Equal(t, "photo", it.Type)
	require.Equal(t, ptr(2), it.Pos)
	require.Equal(t, "small,large", it.ThumbnailStatus)
	info := marshalToMap(t, it.Info)
	require.Equal(t, "IMG.jpg", info["name"])
	require.Equal(t, "IMG", info["title"])
	require.Equal(t, "desc", info["description"])
	require.Equal(t, "2020-05-01 12:00:00", info["takendate"])
	require.Equal(t, "2020-05-01 12:00:00", info["createdate"])
	require.Equal(t, float64(1234), info["size"])
	require.Equal(t, float64(1280), info["resolutionx"])
	require.Equal(t, false, info["rotated"])
	require.Equal(t, float64(1), info["rotation"])
	require.Equal(t, float64(37.9), info["lat"])
	require.Equal(t, float64(-122.5), info["lng"])
	require.Equal(t, share, info["sharepath"])
	require.Equal(t, "private", info["type"])
	require.Equal(t, "0", info["hits"])
	require.Equal(t, float64(0), info["duration"])
	require.Equal(t, map[string]any{"lat": float64(37.9), "lng": float64(-122.5)}, info["gps"])
	add := marshalToMap(t, it.Additional)
	require.Len(t, add, 2)
	exif := add["photo_exif"].(map[string]any)
	require.Equal(t, "Apple", exif["camera"])
	require.Equal(t, "iPhone", exif["camera_model"])
	require.Equal(t, "f/2.8", exif["aperture"])
	require.Equal(t, "3.8 mm", exif["focal_length"])
	require.Equal(t, "2020-05-01 12:00:00", exif["takendate"])
	require.Equal(t, float64(320), exif["iso"])
	require.Equal(t, map[string]any{"lat": float64(37.9), "lng": float64(-122.5)}, exif["gps"])
	thumb := add["thumb_size"].(map[string]any)
	require.Equal(t, "", thumb["sig"])

	// видео без метаданных не падает; неподходящие additional игнорируются
	video := seedMedia(t, db, album, "video", "clip.mp4", time.Unix(1500000000, 0), nil)
	require.NoError(t, db.Preload("MediaURL").Find(&video).Error)
	vit := buildMediaItem(lib, &video, share, parseAdditional("video_codec,video_quality,photo_exif"), nil)
	vinfo := marshalToMap(t, vit.Info)
	require.Equal(t, map[string]any{"lat": float64(0), "lng": float64(0)}, vinfo["gps"])
	vadd := marshalToMap(t, vit.Additional)
	require.NotContains(t, vadd, "photo_exif")
	require.Equal(t, map[string]any{
		"container": "mp4", "vcodec": "", "acodec": "",
		"resolutionx": float64(0), "resolutiony": float64(0),
		"video_bitrate": float64(0), "audio_bitrate": float64(0),
	}, vadd["video_codec"])
	qualities := vadd["video_quality"].([]any)
	require.Len(t, qualities, 1)
	q := qualities[0].(map[string]any)
	require.NotEmpty(t, q["id"])
	require.Equal(t, "mp4", q["container"])
	require.Equal(t, "", q["vcodec"])
	require.Equal(t, "", q["acodec"])
	require.Equal(t, "", q["profile_name"])
	require.Equal(t, float64(0), q["resolutionx"])
	require.Equal(t, float64(0), q["resolutiony"])
	require.Equal(t, float64(0), q["video_bitrate"])
	require.Equal(t, float64(0), q["audio_bitrate"])
	require.Equal(t, float64(0), q["filesize"])
	require.Nil(t, buildMediaItem(lib, &video, share, nil, nil).Additional) // additional: null
}

func TestMediaItemWithVideoMetadataMatchesAndroidModels(t *testing.T) {
	h, db := testHandler(t)
	user := createTestUser(t, db, "alice", "pw", false)
	album := seedAlbum(t, db, "2020", "/lib/2020", nil, user)
	photo := seedMedia(t, db, album, "photo", "plain.jpg", time.Unix(1500000000, 0), nil)
	require.NoError(t, db.Preload("MediaURL").Find(&photo, photo.ID).Error)
	video := seedMedia(t, db, album, "video", "clip.mp4", time.Unix(1500000000, 0), nil)
	seedMediaURL(t, db, &video, models.MediaOriginal, "clip.mp4", 0, 0, 54321)
	vm := models.VideoMetadata{
		Width: 1920, Height: 1080, Duration: 12.7,
		Codec: ptr("H.264 / AVC"), Bitrate: ptr("5000000"), Audio: ptr("Stereo audio"),
	}
	require.NoError(t, db.Create(&vm).Error)
	require.NoError(t, db.Model(&video).Update("video_metadata_id", vm.ID).Error)
	require.NoError(t, db.Preload("MediaURL").Preload("VideoMetadata").Find(&video, video.ID).Error)

	lib, err := h.loadLibrary(user)
	require.NoError(t, err)
	share := mustAlbumSharepath(t, lib, &album)

	pit := buildMediaItem(lib, &photo, share, parseAdditional("photo_exif,thumb_size"), nil)
	pinfo := marshalToMap(t, pit.Info)
	require.Equal(t, map[string]any{"lat": float64(0), "lng": float64(0)}, pinfo["gps"])
	pexif := marshalToMap(t, pit.Additional)["photo_exif"].(map[string]any)
	require.Equal(t, map[string]any{"lat": float64(0), "lng": float64(0)}, pexif["gps"])

	vit := buildMediaItem(lib, &video, share, parseAdditional("video_codec,video_quality,thumb_size"), nil)
	vinfo := marshalToMap(t, vit.Info)
	require.Equal(t, float64(1920), vinfo["resolutionx"])
	require.Equal(t, float64(1080), vinfo["resolutiony"])
	require.Equal(t, float64(12), vinfo["duration"])
	require.Equal(t, share, vinfo["sharepath"])
	require.Equal(t, "private", vinfo["type"])
	vadd := marshalToMap(t, vit.Additional)
	require.Equal(t, map[string]any{
		"container": "mp4", "vcodec": "H.264 / AVC", "acodec": "",
		"resolutionx": float64(1920), "resolutiony": float64(1080),
		"video_bitrate": float64(5000000), "audio_bitrate": float64(0),
	}, vadd["video_codec"])
	qualities := vadd["video_quality"].([]any)
	require.Len(t, qualities, 1)
	q := qualities[0].(map[string]any)
	require.NotEmpty(t, q["id"])
	require.Equal(t, "mp4", q["container"])
	require.Equal(t, "H.264 / AVC", q["vcodec"])
	require.Equal(t, "", q["acodec"])
	require.Equal(t, "", q["profile_name"])
	require.Equal(t, float64(1920), q["resolutionx"])
	require.Equal(t, float64(1080), q["resolutiony"])
	require.Equal(t, float64(5000000), q["video_bitrate"])
	require.Equal(t, float64(0), q["audio_bitrate"])
	require.Equal(t, float64(54321), q["filesize"])
	require.Equal(t, "", marshalToMap(t, vit.Additional)["thumb_size"].(map[string]any)["sig"])
}
