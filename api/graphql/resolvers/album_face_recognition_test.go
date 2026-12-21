package resolvers

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/photoview/photoview/api/database"
	"github.com/photoview/photoview/api/graphql/auth"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/graphql/models/actions"
	"github.com/photoview/photoview/api/scanner/face_detection"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type resolverFaceDetector struct{}

func (resolverFaceDetector) ReloadFacesFromDatabase(*gorm.DB) error { return nil }
func (resolverFaceDetector) DetectFaces(*gorm.DB, *models.Media) error {
	return nil
}
func (resolverFaceDetector) DeleteFacesForAlbums(*gorm.DB, []int) error { return nil }
func (resolverFaceDetector) MergeCategories(int32, int32)               {}
func (resolverFaceDetector) MergeImageFaces([]int, int32)               {}
func (resolverFaceDetector) RecognizeUnlabeledFaces(*gorm.DB, *models.User) ([]*models.ImageFace, error) {
	return nil, nil
}

func openAlbumFaceRecognitionResolverTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:album_face_resolvers_%d?mode=memory&cache=shared&_foreign_keys=ON", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })
	require.NoError(t, database.MigrateDatabase(db))
	require.NoError(t, db.Exec("PRAGMA foreign_keys = ON").Error)
	return db
}

func TestAlbumFaceRecognitionResolvers(t *testing.T) {
	previous := face_detection.GlobalFaceDetector
	face_detection.GlobalFaceDetector = resolverFaceDetector{}
	t.Cleanup(func() { face_detection.GlobalFaceDetector = previous })

	db := openAlbumFaceRecognitionResolverTestDB(t)
	admin := &models.User{Username: "face_resolver_admin", Admin: true}
	regular := &models.User{Username: "face_resolver_regular"}
	require.NoError(t, db.Create(admin).Error)
	require.NoError(t, db.Create(regular).Error)
	adminCtx := auth.AddUserToContext(context.Background(), admin)
	regularCtx := auth.AddUserToContext(context.Background(), regular)

	root := &models.Album{Title: "Internet", Path: "/lib/face-resolver/root", FaceRecognitionMode: models.FaceRecognitionModeInherit}
	require.NoError(t, db.Create(root).Error)
	child := &models.Album{Title: "Family", Path: "/lib/face-resolver/root/child", ParentAlbumID: &root.ID, FaceRecognitionMode: models.FaceRecognitionModeInherit}
	require.NoError(t, db.Create(child).Error)

	resolver := &Resolver{database: db}
	albumResolver := &albumResolver{Resolver: resolver}
	mutation := &mutationResolver{Resolver: resolver}

	mode, err := albumResolver.FaceRecognitionMode(adminCtx, root)
	require.NoError(t, err)
	require.Equal(t, models.FaceRecognitionModeInherit, mode)

	effective, err := albumResolver.EffectiveFaceRecognitionMode(adminCtx, root)
	require.NoError(t, err)
	require.Equal(t, models.FaceRecognitionModeEnabled, effective)

	source, err := albumResolver.FaceRecognitionSourceAlbum(adminCtx, root)
	require.NoError(t, err)
	require.Nil(t, source)

	for _, ctx := range []context.Context{context.Background(), regularCtx} {
		_, err = albumResolver.FaceRecognitionMode(ctx, root)
		require.Error(t, err)
		_, err = albumResolver.EffectiveFaceRecognitionMode(ctx, root)
		require.Error(t, err)
		_, err = albumResolver.FaceRecognitionSourceAlbum(ctx, root)
		require.Error(t, err)
	}

	_, err = mutation.SetAlbumFaceRecognitionMode(context.Background(), root.ID, models.FaceRecognitionModeDisabled)
	require.ErrorIs(t, err, auth.ErrUnauthorized)
	_, err = mutation.SetAlbumFaceRecognitionMode(regularCtx, root.ID, models.FaceRecognitionModeDisabled)
	require.EqualError(t, err, "forbidden")
	_, err = mutation.SetAlbumFaceRecognitionMode(adminCtx, root.ID, models.FaceRecognitionMode("bogus"))
	require.ErrorIs(t, err, actions.ErrInvalidFaceRecognitionMode)
	_, err = mutation.SetAlbumFaceRecognitionMode(adminCtx, 999999, models.FaceRecognitionModeDisabled)
	require.EqualError(t, err, "album not found")

	updated, err := mutation.SetAlbumFaceRecognitionMode(adminCtx, root.ID, models.FaceRecognitionModeDisabled)
	require.NoError(t, err)
	require.Equal(t, models.FaceRecognitionModeDisabled, updated.FaceRecognitionMode)

	mode, err = albumResolver.FaceRecognitionMode(adminCtx, child)
	require.NoError(t, err)
	require.Equal(t, models.FaceRecognitionModeInherit, mode)

	effective, err = albumResolver.EffectiveFaceRecognitionMode(adminCtx, child)
	require.NoError(t, err)
	require.Equal(t, models.FaceRecognitionModeDisabled, effective)

	source, err = albumResolver.FaceRecognitionSourceAlbum(adminCtx, child)
	require.NoError(t, err)
	require.NotNil(t, source)
	require.Equal(t, root.ID, source.ID)
	require.Equal(t, "Internet", source.Title)

	updated, err = mutation.SetAlbumFaceRecognitionMode(adminCtx, child.ID, models.FaceRecognitionModeEnabled)
	require.NoError(t, err)
	require.Equal(t, models.FaceRecognitionModeEnabled, updated.FaceRecognitionMode)

	effective, err = albumResolver.EffectiveFaceRecognitionMode(adminCtx, child)
	require.NoError(t, err)
	require.Equal(t, models.FaceRecognitionModeEnabled, effective)

	source, err = albumResolver.FaceRecognitionSourceAlbum(adminCtx, child)
	require.NoError(t, err)
	require.NotNil(t, source)
	require.Equal(t, child.ID, source.ID)
	require.Equal(t, "Family", source.Title)

	require.NoError(t, db.Exec("UPDATE albums SET face_recognition_mode = ? WHERE id = ?", "bogus", root.ID).Error)
	var rootReloaded models.Album
	require.NoError(t, db.First(&rootReloaded, root.ID).Error)
	mode, err = albumResolver.FaceRecognitionMode(adminCtx, &rootReloaded)
	require.NoError(t, err)
	require.Equal(t, models.FaceRecognitionModeInherit, mode)

	face_detection.GlobalFaceDetector = nil
	effective, err = albumResolver.EffectiveFaceRecognitionMode(adminCtx, child)
	require.NoError(t, err)
	require.Equal(t, models.FaceRecognitionModeDisabled, effective)

	source, err = albumResolver.FaceRecognitionSourceAlbum(adminCtx, child)
	require.NoError(t, err)
	require.Nil(t, source)

	var childReloaded models.Album
	require.NoError(t, db.First(&childReloaded, child.ID).Error)
	mode, err = albumResolver.FaceRecognitionMode(adminCtx, &childReloaded)
	require.NoError(t, err)
	require.Equal(t, models.FaceRecognitionModeEnabled, mode)

	updated, err = mutation.SetAlbumFaceRecognitionMode(adminCtx, root.ID, models.FaceRecognitionModeEnabled)
	require.NoError(t, err)
	require.Equal(t, models.FaceRecognitionModeEnabled, updated.FaceRecognitionMode)
}
