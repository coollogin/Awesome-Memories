package authorization

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/photoview/photoview/api/database"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type countingLogger struct {
	logger.Interface
	count *int
}

func (l countingLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	sql, _ := fc()
	if strings.TrimSpace(sql) != "" {
		*l.count++
	}
}

func TestServiceAuthorizer(t *testing.T) {
	db := openTestDB(t) // sqlite in-memory + database.MigrateDatabase
	alice := createUser(t, db, "alice", false)
	bob := createUser(t, db, "bob", true)
	root := models.Album{Title: "root", Path: "/lib/root"}
	child := models.Album{Title: "child", Path: "/lib/root/child", ParentAlbumID: &root.ID}
	nested := models.Album{Title: "nested", Path: "/lib/root/child/nested", ParentAlbumID: &child.ID}
	require.NoError(t, db.Create(&root).Error)
	require.NoError(t, db.Model(alice).Association("Albums").Append(&root))
	require.NoError(t, db.Create(&child).Error)
	require.NoError(t, db.Create(&nested).Error)
	a := NewAuthorizer(db)

	ok, err := a.CanReadAlbum(alice, &child) // владение родителем наследуется вниз
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = a.CanReadAlbum(alice, &root)
	require.NoError(t, err)
	require.True(t, ok)
	bobOnly := models.Album{Title: "bob-only", Path: "/lib/bob"}
	require.NoError(t, db.Create(&bobOnly).Error)
	ok, err = a.CanReadAlbum(alice, &bobOnly)
	require.NoError(t, err)
	require.False(t, ok)
	ok, err = a.CanReadAlbum(bob, &nested)
	require.NoError(t, err)
	require.True(t, ok) // админ видит всё

	roots, err := a.AccessibleTopLevelAlbums(alice)
	require.NoError(t, err)
	require.Equal(t, []int{root.ID}, albumIDs(roots))
	ids, err := a.AccessibleAlbumIDs(alice)
	require.NoError(t, err)
	require.ElementsMatch(t, []int{root.ID, child.ID, nested.ID}, ids)
	m := models.Media{Path: "/lib/bob/x.jpg", AlbumID: bobOnly.ID, Type: models.MediaTypePhoto}
	ok, err = a.CanReadMedia(alice, &m)
	require.NoError(t, err)
	require.False(t, ok)
}

func TestAccessibleAlbumsSingleQuery(t *testing.T) {
	db := openTestDB(t)
	alice := createUser(t, db, "alice", false)
	admin := createUser(t, db, "admin", true)
	root := models.Album{Title: "root", Path: "/lib/root"}
	require.NoError(t, db.Create(&root).Error)
	require.NoError(t, db.Model(alice).Association("Albums").Append(&root))
	child := models.Album{Title: "child", Path: "/lib/root/child", ParentAlbumID: &root.ID}
	require.NoError(t, db.Create(&child).Error)
	grandchild := models.Album{Title: "grandchild", Path: "/lib/root/child/grandchild", ParentAlbumID: &child.ID}
	require.NoError(t, db.Create(&grandchild).Error)
	sibling := models.Album{Title: "sibling", Path: "/lib/root/sibling", ParentAlbumID: &root.ID}
	require.NoError(t, db.Create(&sibling).Error)
	foreign := models.Album{Title: "foreign", Path: "/lib/foreign"}
	require.NoError(t, db.Create(&foreign).Error)
	a := NewAuthorizer(db)

	count := 0
	origLogger := db.Logger
	db.Logger = countingLogger{Interface: origLogger, count: &count}
	defer func() { db.Logger = origLogger }()

	ids, err := a.AccessibleAlbumIDs(alice)
	require.NoError(t, err)
	require.ElementsMatch(t, []int{root.ID, child.ID, grandchild.ID, sibling.ID}, ids)
	require.LessOrEqual(t, count, 4)

	count = 0
	roots, err := a.AccessibleTopLevelAlbums(alice)
	require.NoError(t, err)
	require.Equal(t, []int{root.ID}, albumIDs(roots))
	require.LessOrEqual(t, count, 4)

	count = 0
	ids, err = a.AccessibleAlbumIDs(admin)
	require.NoError(t, err)
	require.ElementsMatch(t, []int{root.ID, child.ID, grandchild.ID, sibling.ID, foreign.ID}, ids)
	require.Equal(t, 1, count)

	count = 0
	roots, err = a.AccessibleTopLevelAlbums(admin)
	require.NoError(t, err)
	require.ElementsMatch(t, []int{root.ID, foreign.ID}, albumIDs(roots))
	require.Equal(t, 1, count)
}

func openTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:auth_%d?mode=memory&cache=shared", time.Now().UnixNano())), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })
	require.NoError(t, database.MigrateDatabase(db))
	return db
}

func createUser(t *testing.T, db *gorm.DB, username string, admin bool) *models.User {
	t.Helper()
	u := &models.User{Username: username, Admin: admin}
	require.NoError(t, db.Create(u).Error)
	return u
}

func albumIDs(albums []models.Album) []int {
	ids := make([]int, 0, len(albums))
	for _, a := range albums {
		ids = append(ids, a.ID)
	}
	return ids
}
