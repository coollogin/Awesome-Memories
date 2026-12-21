package authorization

import (
	"math"
	"testing"
	"time"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/stretchr/testify/require"
)

func TestAlbumACLEntryTableAndUniqueUserPair(t *testing.T) {
	db := openTestDB(t)
	alice := createUser(t, db, "alice", false)
	album := models.Album{Title: "root", Path: "/lib/root"}
	require.NoError(t, db.Create(&album).Error)

	entry := models.AlbumACLEntry{
		AlbumID:   album.ID,
		UserID:    &alice.ID,
		AllowMask: 1,
		DenyMask:  4,
	}
	require.NoError(t, db.Create(&entry).Error)

	var stored models.AlbumACLEntry
	require.NoError(t, db.First(&stored, entry.ID).Error)
	require.Equal(t, 1, stored.AllowMask)
	require.Equal(t, 4, stored.DenyMask)
	require.NotNil(t, stored.UserID)

	duplicate := models.AlbumACLEntry{
		AlbumID:   album.ID,
		UserID:    &alice.ID,
		AllowMask: 1,
	}
	require.Error(t, db.Create(&duplicate).Error)

	groupEntry := models.AlbumACLEntry{
		AlbumID:   album.ID,
		AllowMask: 2,
	}
	require.NoError(t, db.Create(&groupEntry).Error)
}

func TestAlbumACLEntryCascadeOnAlbumDelete(t *testing.T) {
	db := openTestDB(t)
	require.NoError(t, db.Exec("PRAGMA foreign_keys = ON").Error)
	alice := createUser(t, db, "alice", false)
	album := models.Album{Title: "root", Path: "/lib/root"}
	require.NoError(t, db.Create(&album).Error)
	entry := models.AlbumACLEntry{
		AlbumID:   album.ID,
		UserID:    &alice.ID,
		AllowMask: 1,
	}
	require.NoError(t, db.Create(&entry).Error)
	require.NoError(t, db.Delete(&album).Error)

	var count int64
	require.NoError(t, db.Model(&models.AlbumACLEntry{}).Where("id = ?", entry.ID).Count(&count).Error)
	require.Zero(t, count)
}

func TestGroupModelsCascade(t *testing.T) {
	db := openTestDB(t)
	require.NoError(t, db.Exec("PRAGMA foreign_keys = ON").Error)
	alice := createUser(t, db, "alice", false)
	bob := createUser(t, db, "bob", false)
	album := models.Album{Title: "root", Path: "/lib/group-root"}
	require.NoError(t, db.Create(&album).Error)

	group := models.Group{Name: "family", Description: stringPtr("relatives")}
	require.NoError(t, db.Create(&group).Error)
	member := models.GroupMember{GroupID: group.ID, UserID: alice.ID}
	require.NoError(t, db.Create(&member).Error)
	require.Error(t, db.Create(&models.GroupMember{GroupID: group.ID, UserID: alice.ID}).Error)

	entry := models.AlbumACLEntry{
		AlbumID:   album.ID,
		GroupID:   &group.ID,
		AllowMask: 1,
	}
	require.NoError(t, db.Create(&entry).Error)

	require.NoError(t, db.Delete(&group).Error)
	var members int64
	require.NoError(t, db.Model(&models.GroupMember{}).Where("group_id = ?", group.ID).Count(&members).Error)
	require.Zero(t, members)
	var entries int64
	require.NoError(t, db.Model(&models.AlbumACLEntry{}).Where("id = ?", entry.ID).Count(&entries).Error)
	require.Zero(t, entries)

	second := models.Group{Name: "friends"}
	require.NoError(t, db.Create(&second).Error)
	require.NoError(t, db.Create(&models.GroupMember{GroupID: second.ID, UserID: bob.ID}).Error)
	require.NoError(t, db.Delete(&bob).Error)
	require.NoError(t, db.Model(&models.GroupMember{}).Where("group_id = ?", second.ID).Count(&members).Error)
	require.Zero(t, members)
}

func stringPtr(value string) *string {
	return &value
}

func TestAuditRecorderDropsSensitiveDetails(t *testing.T) {
	db := openTestDB(t)
	alice := createUser(t, db, "alice", false)
	targetID := 42
	recorder := AuditRecorder{DB: db}
	require.NoError(t, recorder.Record(nil, alice, "acl.set", "album", &targetID, "success", map[string]any{
		"album_id": 42,
		"user_id":  alice.ID,
		"token":    "secret-value",
		"password": "hunter2",
		"path":     "/photos/private.jpg",
		"query":    "token=abc",
	}))

	var event models.AuditEvent
	require.NoError(t, db.First(&event).Error)
	require.Equal(t, "alice", event.ActorUsername)
	require.Equal(t, "acl.set", event.Action)
	require.Equal(t, "album", event.TargetType)
	require.NotNil(t, event.TargetID)
	require.Equal(t, 42, *event.TargetID)
	require.Contains(t, event.Details, "album_id")
	require.NotContains(t, event.Details, "secret-value")
	require.NotContains(t, event.Details, "hunter2")
	require.NotContains(t, event.Details, "private.jpg")
	require.NotContains(t, event.Details, "token=abc")
}

func TestAuditRecorderDoesNotPersistOnInvalidDetails(t *testing.T) {
	db := openTestDB(t)
	recorder := AuditRecorder{DB: db}
	err := recorder.Record(nil, nil, "acl.set", "album", nil, "success", map[string]any{
		"value": math.NaN(),
	})
	require.Error(t, err)

	var count int64
	require.NoError(t, db.Model(&models.AuditEvent{}).Count(&count).Error)
	require.Zero(t, count)

	require.NoError(t, recorder.Record(nil, nil, "acl.set", "album", nil, "", map[string]any{
		"album_id": time.Now().Unix(),
	}))
	var event models.AuditEvent
	require.NoError(t, db.First(&event).Error)
	require.Equal(t, "success", event.Result)
	require.Equal(t, "", event.ActorUsername)
}
