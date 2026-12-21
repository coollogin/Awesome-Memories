package backup

import (
	"testing"
	"time"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func seedBackupFixture(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	created := int64(0)
	create := func(value any) {
		require.NoError(t, db.Omit(clause.Associations).Create(value).Error)
		created++
	}

	adminPassword := "$2a$04$synthetichashvalue"
	userPassword := "$2a$04$anothersynthetichash"
	admin := &models.User{Username: "admin", Password: &adminPassword, Admin: true}
	create(admin)
	alice := &models.User{Username: "alice", Password: &userPassword, Admin: false}
	create(alice)

	create(&models.AccessToken{UserID: alice.ID, Value: "token-alice", Expire: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)})
	lang := models.LanguageTranslationRussian
	create(&models.UserPreferences{UserID: alice.ID, Language: &lang})

	create(&models.SiteInfo{InitialSetup: true, PeriodicScanInterval: 3600, ConcurrentWorkers: 2})

	rootAlbum := &models.Album{
		Title:               "Root",
		Path:                "/photos/root",
		FaceRecognitionMode: models.FaceRecognitionModeInherit,
	}
	create(rootAlbum)
	childAlbum := &models.Album{
		Title:               "Child",
		Path:                "/photos/root/child",
		ParentAlbumID:       &rootAlbum.ID,
		FaceRecognitionMode: models.FaceRecognitionModeEnabled,
	}
	create(childAlbum)

	dateShot := time.Date(2025, 5, 4, 3, 2, 1, 0, time.UTC)
	exif := &models.MediaEXIF{
		Description:   stringPointer("fixture exif"),
		Camera:        stringPointer("Synthetic Camera"),
		DateShot:      &dateShot,
		OffsetSecShot: intPointer(3600),
		Exposure:      floatPointer(1.0 / 125.0),
		Aperture:      floatPointer(2.8),
		Iso:           int64Pointer(200),
		GPSLatitude:   floatPointer(55.75),
		GPSLongitude:  floatPointer(37.61),
	}
	create(exif)
	videoMetadata := &models.VideoMetadata{
		Width:     1920,
		Height:    1080,
		Duration:  12.5,
		Codec:     stringPointer("h264"),
		Framerate: floatPointer(30.0),
	}
	create(videoMetadata)

	photo := &models.Media{
		Title:    "Photo",
		Path:     "/photos/root/photo.jpg",
		AlbumID:  rootAlbum.ID,
		ExifID:   &exif.ID,
		DateShot: dateShot,
		Type:     models.MediaTypePhoto,
	}
	create(photo)
	video := &models.Media{
		Title:           "Video",
		Path:            "/photos/root/child/video.mp4",
		AlbumID:         childAlbum.ID,
		VideoMetadataID: &videoMetadata.ID,
		DateShot:        dateShot.Add(time.Hour),
		Type:            models.MediaTypeVideo,
	}
	create(video)

	create(&models.MediaURL{
		MediaID:     photo.ID,
		MediaName:   "photo_thumb.jpg",
		Width:       320,
		Height:      240,
		Purpose:     models.PhotoThumbnail,
		ContentType: "image/jpeg",
		FileSize:    1234,
	})
	create(&models.MediaURL{
		MediaID:     photo.ID,
		MediaName:   "photo_original.jpg",
		Width:       4000,
		Height:      3000,
		Purpose:     models.MediaOriginal,
		ContentType: "image/jpeg",
		FileSize:    456789,
	})

	expire := time.Date(2027, 2, 3, 4, 5, 6, 0, time.UTC)
	sharePassword := "share-secret"
	create(&models.ShareToken{
		Value:    "share-token-value",
		OwnerID:  admin.ID,
		Label:    stringPointer("fixture share"),
		Expire:   &expire,
		Password: &sharePassword,
		AlbumID:  &rootAlbum.ID,
		MediaID:  &photo.ID,
	})

	create(&models.UserMediaData{UserID: alice.ID, MediaID: photo.ID, Favorite: true})
	create(&models.UserAlbums{UserID: alice.ID, AlbumID: rootAlbum.ID})

	group := &models.Group{ID: 1, Name: "fixture-group", Description: stringPointer("fixture group")}
	create(group)
	create(&models.GroupMember{GroupID: group.ID, UserID: alice.ID, CreatedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)})
	allowMask, denyMask := 7, 2
	create(&models.AlbumACLEntry{
		AlbumID:         rootAlbum.ID,
		UserID:          &alice.ID,
		GroupID:         &group.ID,
		AllowMask:       allowMask,
		DenyMask:        denyMask,
		CreatedByUserID: &admin.ID,
		UpdatedByUserID: &admin.ID,
	})

	create(&models.AuditEvent{
		ActorUserID:   &admin.ID,
		ActorUsername: admin.Username,
		Action:        "fixture.action",
		TargetType:    "fixture",
		Result:        "success",
		Details:       `{"fixture":true}`,
	})

	faceGroup := &models.FaceGroup{Label: stringPointer("Fixture Person"), Hidden: false}
	create(faceGroup)
	descriptor := models.FaceDescriptor{}
	descriptor[0] = 0.25
	descriptor[1] = -0.5
	create(&models.ImageFace{
		FaceGroupID: faceGroup.ID,
		MediaID:     photo.ID,
		Descriptor:  descriptor,
		Rectangle:   models.FaceRectangle{MinX: 0.1, MaxX: 0.4, MinY: 0.2, MaxY: 0.6},
	})

	create(&models.DSPhotoSession{
		UserID:     admin.ID,
		TokenHash:  "fixture-dsphoto-token-hash",
		ExpiresAt:  time.Date(2027, 3, 4, 5, 6, 7, 0, time.UTC),
		RememberMe: true,
	})

	create(&models.MediaMetadata{
		MediaID:                 photo.ID,
		Revision:                1,
		SyncStatus:              models.MetadataSyncNotImported,
		TagsInitialized:         true,
		DescriptionsInitialized: true,
	})
	create(&models.MediaMetadataTag{
		MediaID:         photo.ID,
		Value:           "fixture-tag",
		Position:        0,
		Origin:          "fixture",
		ObservedAt:      time.Date(2026, 4, 5, 6, 7, 8, 0, time.UTC),
		UpdatedByUserID: &admin.ID,
	})
	create(&models.MediaMetadataDescription{
		MediaID:         photo.ID,
		Lang:            "en",
		Text:            "fixture description",
		Position:        0,
		Origin:          "fixture",
		ObservedAt:      time.Date(2026, 4, 5, 6, 7, 8, 0, time.UTC),
		UpdatedByUserID: &admin.ID,
	})
	create(&models.MediaMetadataSource{
		MediaID:     photo.ID,
		Source:      models.MetadataSourceEmbeddedXMP,
		Present:     true,
		Fingerprint: "fixture-fingerprint",
		Snapshot:    `{"fixture":true}`,
		ObservedAt:  time.Date(2026, 4, 5, 6, 7, 8, 0, time.UTC),
	})
	create(&models.MediaMetadataConflict{
		MediaID:        photo.ID,
		Field:          "description",
		Lang:           "en",
		Reason:         "fixture",
		ResolutionRule: "fixture",
		Candidates:     `[]`,
		Resolved:       false,
	})
	create(&models.MediaMetadataWriteback{
		MediaID:           photo.ID,
		UserID:            &admin.ID,
		Status:            "completed",
		Revision:          1,
		Fingerprint:       "fixture-writeback",
		OverwriteExternal: true,
		Targets:           `[]`,
		BackupDir:         "",
		ManifestPath:      "",
		StartedAt:         time.Date(2026, 4, 5, 6, 7, 8, 0, time.UTC),
	})

	return created
}

func stringPointer(value string) *string { return &value }
func intPointer(value int) *int          { return &value }
func int64Pointer(value int64) *int64    { return &value }
func floatPointer(value float64) *float64 {
	return &value
}

func fixtureAdmin(t *testing.T, db *gorm.DB) *models.User {
	t.Helper()
	admin := &models.User{}
	require.NoError(t, db.Where("username = ?", "admin").First(admin).Error)
	return admin
}
