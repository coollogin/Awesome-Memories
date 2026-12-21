package actions_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/database"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/graphql/models/actions"
	"github.com/photoview/photoview/api/metadata"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func openMetadataActionsTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:metadata_actions_%d?mode=memory&cache=shared&_foreign_keys=ON", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })
	require.NoError(t, database.MigrateDatabase(db))
	require.NoError(t, db.Exec("PRAGMA foreign_keys = ON").Error)
	return db
}

type metadataActionFixtures struct {
	db     *gorm.DB
	album  models.Album
	media  models.Media
	owner  *models.User
	reader *models.User
	writer *models.User
	denied *models.User
	admin  *models.User
}

func setupMetadataActionFixtures(t *testing.T) metadataActionFixtures {
	t.Helper()
	db := openMetadataActionsTestDB(t)
	owner := &models.User{Username: "owner"}
	reader := &models.User{Username: "reader"}
	writer := &models.User{Username: "writer"}
	denied := &models.User{Username: "denied"}
	admin := &models.User{Username: "admin", Admin: true}
	for _, user := range []*models.User{owner, reader, writer, denied, admin} {
		require.NoError(t, db.Create(user).Error)
	}

	album := models.Album{Title: "root", Path: "/lib/root"}
	require.NoError(t, db.Create(&album).Error)
	require.NoError(t, db.Model(owner).Association("Albums").Append(&album))
	require.NoError(t, db.Create(&models.AlbumACLEntry{
		AlbumID: album.ID, UserID: &reader.ID, AllowMask: int(authorization.PermissionRead),
	}).Error)
	require.NoError(t, db.Create(&models.AlbumACLEntry{
		AlbumID: album.ID, UserID: &writer.ID, AllowMask: int(authorization.PermissionRead | authorization.PermissionWrite),
	}).Error)

	media := models.Media{
		Title: "photo.jpg", Path: "/lib/root/photo.jpg", AlbumID: album.ID,
		DateShot: time.Now().UTC(), Type: models.MediaTypePhoto,
	}
	require.NoError(t, db.Create(&media).Error)

	return metadataActionFixtures{
		db: db, album: album, media: media,
		owner: owner, reader: reader, writer: writer, denied: denied, admin: admin,
	}
}

func TestGetMediaMetadataEnforcesReadACL(t *testing.T) {
	f := setupMetadataActionFixtures(t)

	_, err := actions.GetMediaMetadata(f.db, f.denied, f.media.ID)
	require.EqualError(t, err, "forbidden")
	_, err = actions.GetMediaMetadata(f.db, nil, f.media.ID)
	require.EqualError(t, err, "unauthorized")

	for _, actor := range []*models.User{f.owner, f.reader, f.admin} {
		view, err := actions.GetMediaMetadata(f.db, actor, f.media.ID)
		require.NoError(t, err)
		require.Equal(t, f.media.ID, view.MediaID)
		require.Equal(t, 0, view.Revision)
		require.Equal(t, string(models.MetadataSyncNotImported), view.SyncStatus)
	}

	_, err = actions.GetMediaMetadata(f.db, f.owner, 999999)
	require.EqualError(t, err, "media not found")
}

func TestMetadataWriteRequiresWriteACLAndRecordsAudit(t *testing.T) {
	f := setupMetadataActionFixtures(t)

	_, err := actions.SetMediaTags(f.db, f.reader, f.media.ID, 0, []string{"tag"})
	require.EqualError(t, err, "forbidden")
	_, err = actions.SetMediaDescription(f.db, f.denied, f.media.ID, 0, "en", "Text")
	require.EqualError(t, err, "forbidden")
	_, err = actions.SetMediaTags(f.db, nil, f.media.ID, 0, []string{"tag"})
	require.EqualError(t, err, "unauthorized")

	view, err := actions.SetMediaTags(f.db, f.writer, f.media.ID, 0, []string{"alpha", "beta"})
	require.NoError(t, err)
	require.Equal(t, 1, view.Revision)
	require.Len(t, view.Tags, 2)

	view, err = actions.SetMediaDescription(f.db, f.writer, f.media.ID, 1, "en", "English secret text")
	require.NoError(t, err)
	require.Equal(t, 2, view.Revision)
	require.Len(t, view.Descriptions, 1)

	view, err = actions.SetMediaDefaultDescription(f.db, f.writer, f.media.ID, 2, "en")
	require.NoError(t, err)
	require.Equal(t, 3, view.Revision)
	require.Len(t, view.Descriptions, 2)

	view, err = actions.DeleteMediaDescription(f.db, f.writer, f.media.ID, 3, "en")
	require.NoError(t, err)
	require.Equal(t, 4, view.Revision)
	require.Len(t, view.Descriptions, 1)

	var events []models.AuditEvent
	require.NoError(t, f.db.Where("action LIKE ?", "metadata.%").Order("id ASC").Find(&events).Error)
	require.Len(t, events, 4)
	require.Equal(t, "metadata.tags.set", events[0].Action)
	require.Equal(t, "metadata.description.set", events[1].Action)
	require.Equal(t, "metadata.description.set_default", events[2].Action)
	require.Equal(t, "metadata.description.delete", events[3].Action)
	for _, event := range events {
		require.NotContains(t, event.Details, "secret")
		require.NotContains(t, event.Details, "alpha")
	}
}

func TestAdminMetadataEditRecordsBypassAndRevisionConflictIsAtomic(t *testing.T) {
	f := setupMetadataActionFixtures(t)

	view, err := actions.SetMediaDescription(f.db, f.admin, f.media.ID, 0, "ru", "Текст")
	require.NoError(t, err)
	require.Equal(t, 1, view.Revision)

	var bypass []models.AuditEvent
	require.NoError(t, f.db.Where("action = ?", "admin.bypass").Find(&bypass).Error)
	require.Len(t, bypass, 1)
	require.Equal(t, "media", bypass[0].TargetType)
	require.Equal(t, f.media.ID, *bypass[0].TargetID)
	require.Contains(t, bypass[0].Details, "metadata.description.set")

	beforeEvents := int64(0)
	require.NoError(t, f.db.Model(&models.AuditEvent{}).Count(&beforeEvents).Error)

	_, err = actions.SetMediaDescription(f.db, f.admin, f.media.ID, 0, "en", "Stale")
	require.ErrorIs(t, err, metadata.ErrRevisionConflict)

	afterView, err := actions.GetMediaMetadata(f.db, f.admin, f.media.ID)
	require.NoError(t, err)
	require.Equal(t, 1, afterView.Revision)
	require.Len(t, afterView.Descriptions, 1)
	require.Equal(t, "Текст", afterView.Descriptions[0].Text)

	afterEvents := int64(0)
	require.NoError(t, f.db.Model(&models.AuditEvent{}).Count(&afterEvents).Error)
	require.Equal(t, beforeEvents, afterEvents)
}
