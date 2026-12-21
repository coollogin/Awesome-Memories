package authorization_test

import (
	"strings"
	"testing"
	"time"

	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/graphql/auth"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/graphql/models/actions"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func testMedia(t *testing.T, db *gorm.DB, albumID int, path string) models.Media {
	t.Helper()
	media := models.Media{Title: path, Path: path, AlbumID: albumID, Type: models.MediaTypePhoto}
	require.NoError(t, db.Create(&media).Error)
	return media
}

func TestShareActionsPermissionsEntropyAndAudit(t *testing.T) {
	db := openACLActionsTestDB(t)
	owner := testUser(t, db, "owner", false)
	readOnly := testUser(t, db, "reader", false)
	manager := testUser(t, db, "manager", false)
	sharer := testUser(t, db, "sharer", false)
	admin := testUser(t, db, "admin", true)
	root := testAlbum(t, db, "root", "/lib/root", nil)
	media := testMedia(t, db, root.ID, "/lib/root/photo.jpg")
	require.NoError(t, db.Model(owner).Association("Albums").Append(&root))
	require.NoError(t, db.Create(&models.AlbumACLEntry{AlbumID: root.ID, UserID: &readOnly.ID, AllowMask: int(authorization.PermissionRead)}).Error)
	require.NoError(t, db.Create(&models.AlbumACLEntry{AlbumID: root.ID, UserID: &manager.ID, AllowMask: int(authorization.PermissionRead | authorization.PermissionManage)}).Error)
	require.NoError(t, db.Create(&models.AlbumACLEntry{AlbumID: root.ID, UserID: &sharer.ID, AllowMask: int(authorization.PermissionRead | authorization.PermissionShare)}).Error)

	password := "share-password"
	albumShare, err := actions.AddAlbumShare(db, owner, root.ID, nil, &password, nil)
	require.NoError(t, err)
	require.Len(t, albumShare.Value, 43)
	require.False(t, strings.ContainsAny(albumShare.Value, "+/="))
	require.NotNil(t, albumShare.Password)
	require.NotEqual(t, password, *albumShare.Password)

	mediaShare, err := actions.AddMediaShare(db, owner, media.ID, nil, nil, nil)
	require.NoError(t, err)
	require.Len(t, mediaShare.Value, 43)

	_, err = actions.AddAlbumShare(db, readOnly, root.ID, nil, nil, nil)
	require.ErrorIs(t, err, auth.ErrUnauthorized)
	_, err = actions.AddMediaShare(db, readOnly, media.ID, nil, nil, nil)
	require.ErrorIs(t, err, auth.ErrUnauthorized)
	_, err = actions.AddAlbumShare(db, manager, root.ID, nil, nil, nil)
	require.ErrorIs(t, err, auth.ErrUnauthorized)
	sharerToken, err := actions.AddAlbumShare(db, sharer, root.ID, nil, nil, nil)
	require.NoError(t, err)
	require.NotNil(t, sharerToken)
	adminToken, err := actions.AddAlbumShare(db, admin, root.ID, nil, nil, nil)
	require.NoError(t, err)
	require.NotNil(t, adminToken)

	legacyToken := models.ShareToken{Value: "legacy8c", OwnerID: owner.ID, AlbumID: &root.ID}
	require.NoError(t, db.Create(&legacyToken).Error)

	readOnlyTokens, err := actions.ListAlbumShares(db, readOnly, root.ID)
	require.NoError(t, err)
	require.Empty(t, readOnlyTokens)
	managerTokens, err := actions.ListAlbumShares(db, manager, root.ID)
	require.NoError(t, err)
	require.NotEmpty(t, managerTokens)
	allValues := make([]string, 0, len(managerTokens))
	for _, item := range managerTokens {
		allValues = append(allValues, item.Value)
	}
	require.Contains(t, allValues, legacyToken.Value)
	require.Contains(t, allValues, albumShare.Value)
	require.Contains(t, allValues, sharerToken.Value)
	require.Contains(t, allValues, adminToken.Value)
	require.NotContains(t, allValues, mediaShare.Value)

	label := "  Family  "
	updated, err := actions.SetShareTokenLabel(db, owner, albumShare.Value, &label)
	require.NoError(t, err)
	require.Equal(t, "Family", *updated.Label)
	expire := time.Now().UTC().Add(time.Hour)
	updated, err = actions.SetExpireShareToken(db, owner, albumShare.Value, &expire)
	require.NoError(t, err)
	require.NotNil(t, updated.Expire)
	updated, err = actions.ProtectShareToken(db, owner, albumShare.Value, &password)
	require.NoError(t, err)
	require.NotNil(t, updated.Password)

	_, err = actions.ProtectShareToken(db, readOnly, albumShare.Value, nil)
	require.Error(t, err)
	_, err = actions.ProtectShareToken(db, manager, albumShare.Value, nil)
	require.Error(t, err)

	var events []models.AuditEvent
	require.NoError(t, db.Order("id ASC").Find(&events).Error)
	require.NotEmpty(t, events)
	tokenValues := []string{albumShare.Value, mediaShare.Value, sharerToken.Value, adminToken.Value}
	for _, event := range events {
		for _, value := range tokenValues {
			require.NotContains(t, event.Details, value)
		}
		require.NotContains(t, event.Details, password)
	}
	var createEvents int64
	require.NoError(t, db.Model(&models.AuditEvent{}).Where("action = ?", "share.create").Count(&createEvents).Error)
	require.Equal(t, int64(4), createEvents)
	var updateEvents int64
	require.NoError(t, db.Model(&models.AuditEvent{}).Where("action = ?", "share.update").Count(&updateEvents).Error)
	require.Equal(t, int64(3), updateEvents)

	adminUpdated, err := actions.ProtectShareToken(db, admin, albumShare.Value, nil)
	require.NoError(t, err)
	require.Nil(t, adminUpdated.Password)

	require.NoError(t, db.Create(&models.AlbumACLEntry{AlbumID: root.ID, UserID: &owner.ID, AllowMask: 0, DenyMask: int(authorization.PermissionShare)}).Error)
	_, err = actions.ProtectShareToken(db, owner, albumShare.Value, &password)
	require.Error(t, err)

	deleted, err := actions.DeleteShareToken(db, owner, albumShare.Value)
	require.NoError(t, err)
	require.Equal(t, albumShare.ID, deleted.ID)
	var deleteEvents int64
	require.NoError(t, db.Model(&models.AuditEvent{}).Where("action = ?", "share.delete").Count(&deleteEvents).Error)
	require.Equal(t, int64(1), deleteEvents)

	_, err = actions.DeleteShareToken(db, manager, mediaShare.Value)
	require.Error(t, err)
	deleted, err = actions.DeleteShareToken(db, admin, mediaShare.Value)
	require.NoError(t, err)
	require.Equal(t, mediaShare.ID, deleted.ID)
}
