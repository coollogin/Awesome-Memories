package database_test

import (
	"strings"
	"testing"
	"time"

	"github.com/photoview/photoview/api/database"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestMigrateDatabaseCreatesDSPhotoSessions(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.Exec("PRAGMA foreign_keys = ON").Error)
	require.NoError(t, database.MigrateDatabase(db))
	require.True(t, db.Migrator().HasTable(&models.DSPhotoSession{}))

	u := models.User{Username: "sess-user"}
	require.NoError(t, db.Create(&u).Error)
	s := models.DSPhotoSession{UserID: u.ID, TokenHash: strings.Repeat("a", 64), ExpiresAt: time.Now().Add(time.Hour)}
	require.NoError(t, db.Create(&s).Error)
	require.Error(t, db.Create(&models.DSPhotoSession{UserID: u.ID, TokenHash: s.TokenHash, ExpiresAt: s.ExpiresAt}).Error)
	require.NoError(t, db.Delete(&u).Error)
	var count int64
	require.NoError(t, db.Model(&models.DSPhotoSession{}).Count(&count).Error)
	require.Zero(t, count)
}
