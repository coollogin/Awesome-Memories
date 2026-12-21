package resolvers

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/99designs/gqlgen/graphql"
	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/database"
	"github.com/photoview/photoview/api/graphql/auth"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/metadata"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func openMetadataResolverTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:metadata_resolvers_%d?mode=memory&cache=shared&_foreign_keys=ON", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })
	require.NoError(t, database.MigrateDatabase(db))
	require.NoError(t, db.Exec("PRAGMA foreign_keys = ON").Error)
	return db
}

type metadataResolverFixtures struct {
	db       *gorm.DB
	resolver *Resolver
	query    *queryResolver
	mutation *mutationResolver
	metadata *mediaMetadataResolver
	media    models.Media
	owner    *models.User
	reader   *models.User
	writer   *models.User
	denied   *models.User
	admin    *models.User
}

func setupMetadataResolverFixtures(t *testing.T) metadataResolverFixtures {
	t.Helper()
	db := openMetadataResolverTestDB(t)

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

	resolver := &Resolver{database: db}
	return metadataResolverFixtures{
		db:       db,
		resolver: resolver,
		query:    &queryResolver{Resolver: resolver},
		mutation: &mutationResolver{Resolver: resolver},
		metadata: &mediaMetadataResolver{Resolver: resolver},
		media:    media,
		owner:    owner,
		reader:   reader,
		writer:   writer,
		denied:   denied,
		admin:    admin,
	}
}

func metadataTestContext(user *models.User) context.Context {
	if user == nil {
		return context.Background()
	}
	return auth.AddUserToContext(context.Background(), user)
}

func metadataAcceptLanguageContext(ctx context.Context, header string) context.Context {
	return graphql.WithOperationContext(ctx, &graphql.OperationContext{
		Headers: http.Header{"Accept-Language": []string{header}},
	})
}

func TestMediaMetadataResolverAuthorizationAndEdits(t *testing.T) {
	f := setupMetadataResolverFixtures(t)

	_, err := f.query.MediaMetadata(context.Background(), f.media.ID)
	require.ErrorIs(t, err, auth.ErrUnauthorized)

	_, err = f.query.MediaMetadata(metadataTestContext(f.denied), f.media.ID)
	require.EqualError(t, err, "forbidden")

	view, err := f.query.MediaMetadata(metadataTestContext(f.reader), f.media.ID)
	require.NoError(t, err)
	require.Equal(t, 0, view.Revision)
	require.Equal(t, f.media.ID, view.MediaID)
	require.Equal(t, string(models.MetadataSyncNotImported), view.SyncStatus)

	_, err = f.mutation.SetMediaTags(metadataTestContext(f.reader), f.media.ID, []string{"x"}, 0)
	require.EqualError(t, err, "forbidden")

	view, err = f.mutation.SetMediaTags(metadataTestContext(f.writer), f.media.ID, []string{"alpha", "beta"}, 0)
	require.NoError(t, err)
	require.Equal(t, 1, view.Revision)
	require.Len(t, view.Tags, 2)

	_, err = f.mutation.SetMediaDescription(metadataTestContext(f.writer), f.media.ID, "en", "English", 0)
	require.ErrorIs(t, err, metadata.ErrRevisionConflict)

	view, err = f.mutation.SetMediaDescription(metadataTestContext(f.writer), f.media.ID, "en", "English", 1)
	require.NoError(t, err)
	require.Equal(t, 2, view.Revision)
	require.Len(t, view.Tags, 2)
	require.Len(t, view.Descriptions, 1)

	view, err = f.query.MediaMetadata(metadataTestContext(f.reader), f.media.ID)
	require.NoError(t, err)
	require.Equal(t, 2, view.Revision)
	require.Len(t, view.Tags, 2)
	require.Len(t, view.Descriptions, 1)

	view, err = f.mutation.SetMediaDescription(metadataTestContext(f.admin), f.media.ID, "de", "Deutsch", 2)
	require.NoError(t, err)
	require.Equal(t, 3, view.Revision)
	require.Len(t, view.Descriptions, 2)

	view, err = f.mutation.SetMediaDefaultDescription(metadataTestContext(f.owner), f.media.ID, "en", 3)
	require.NoError(t, err)
	require.Equal(t, 4, view.Revision)
	require.Len(t, view.Descriptions, 3)

	view, err = f.mutation.DeleteMediaDescription(metadataTestContext(f.owner), f.media.ID, "de", 4)
	require.NoError(t, err)
	require.Equal(t, 5, view.Revision)
	require.Len(t, view.Descriptions, 2)

	_, err = f.mutation.SetMediaTags(metadataTestContext(f.denied), f.media.ID, []string{"x"}, 5)
	require.EqualError(t, err, "forbidden")
}

func TestMediaMetadataResolverDescriptionLanguageResolution(t *testing.T) {
	f := setupMetadataResolverFixtures(t)
	ownerCtx := metadataTestContext(f.owner)

	_, err := f.mutation.SetMediaDescription(ownerCtx, f.media.ID, "en", "English text", 0)
	require.NoError(t, err)
	_, err = f.mutation.SetMediaDescription(ownerCtx, f.media.ID, "ru-RU", "Русский текст", 1)
	require.NoError(t, err)
	_, err = f.mutation.SetMediaDescription(ownerCtx, f.media.ID, "de", "Deutsch", 2)
	require.NoError(t, err)
	_, err = f.mutation.SetMediaDefaultDescription(ownerCtx, f.media.ID, "en", 3)
	require.NoError(t, err)

	readerCtx := metadataTestContext(f.reader)
	view, err := f.query.MediaMetadata(readerCtx, f.media.ID)
	require.NoError(t, err)
	require.Equal(t, 4, view.Revision)

	t.Run("explicit canonical language", func(t *testing.T) {
		lang := "RU-ru"
		selected, err := f.metadata.Description(readerCtx, view, &lang)
		require.NoError(t, err)
		require.Equal(t, "Русский текст", selected.Text)
		require.Equal(t, "ru-RU", selected.SelectedLang)
		require.Equal(t, "ru-RU", selected.RequestedLang)
		require.False(t, selected.FallbackUsed)
	})

	t.Run("explicit language primary fallback", func(t *testing.T) {
		lang := "ru-BY"
		selected, err := f.metadata.Description(readerCtx, view, &lang)
		require.NoError(t, err)
		require.Equal(t, "Русский текст", selected.Text)
		require.Equal(t, "ru-RU", selected.SelectedLang)
		require.Equal(t, "ru-BY", selected.RequestedLang)
		require.True(t, selected.FallbackUsed)
	})

	t.Run("x-default fallback", func(t *testing.T) {
		lang := "fr"
		selected, err := f.metadata.Description(readerCtx, view, &lang)
		require.NoError(t, err)
		require.Equal(t, "English text", selected.Text)
		require.Equal(t, "x-default", selected.SelectedLang)
		require.Equal(t, "fr", selected.RequestedLang)
		require.True(t, selected.FallbackUsed)
	})

	pref := models.LanguageTranslationGerman
	require.NoError(t, f.db.Create(&models.UserPreferences{
		UserID: f.reader.ID, Language: &pref,
	}).Error)

	t.Run("user preference precedes Accept-Language", func(t *testing.T) {
		ctx := metadataAcceptLanguageContext(readerCtx, "ru-RU,ru;q=0.9")
		selected, err := f.metadata.Description(ctx, view, nil)
		require.NoError(t, err)
		require.Equal(t, "Deutsch", selected.Text)
		require.Equal(t, "de", selected.SelectedLang)
		require.Equal(t, "de", selected.RequestedLang)
		require.False(t, selected.FallbackUsed)
	})

	t.Run("explicit language precedes user preference", func(t *testing.T) {
		ctx := metadataAcceptLanguageContext(readerCtx, "ru-RU,ru;q=0.9")
		lang := "en"
		selected, err := f.metadata.Description(ctx, view, &lang)
		require.NoError(t, err)
		require.Equal(t, "English text", selected.Text)
		require.Equal(t, "en", selected.SelectedLang)
		require.Equal(t, "en", selected.RequestedLang)
		require.False(t, selected.FallbackUsed)
	})

	t.Run("Accept-Language used without preference", func(t *testing.T) {
		ctx := metadataAcceptLanguageContext(metadataTestContext(f.writer), "ru-BY;q=0.9, en;q=0.8")
		selected, err := f.metadata.Description(ctx, view, nil)
		require.NoError(t, err)
		require.Equal(t, "Русский текст", selected.Text)
		require.Equal(t, "ru-RU", selected.SelectedLang)
		require.Equal(t, "ru-BY", selected.RequestedLang)
		require.True(t, selected.FallbackUsed)
	})

	t.Run("empty descriptions", func(t *testing.T) {
		emptyView := &models.MetadataView{MediaID: f.media.ID, Descriptions: []models.MetadataDescription{}}
		lang := "en"
		selected, err := f.metadata.Description(readerCtx, emptyView, &lang)
		require.NoError(t, err)
		require.Equal(t, "", selected.Text)
		require.Equal(t, "", selected.SelectedLang)
		require.Equal(t, "en", selected.RequestedLang)
		require.False(t, selected.FallbackUsed)
	})
}

func TestMediaMetadataResolverDuplicateLangConflict(t *testing.T) {
	f := setupMetadataResolverFixtures(t)
	ownerCtx := metadataTestContext(f.owner)

	require.NoError(t, f.db.Create(&models.MediaMetadata{
		MediaID:    f.media.ID,
		Revision:   1,
		SyncStatus: models.MetadataSyncConflict,
	}).Error)
	require.NoError(t, f.db.Create(&models.MediaMetadataConflict{
		MediaID:    f.media.ID,
		Field:      metadata.ConflictFieldDescription,
		Lang:       "ru",
		Reason:     metadata.ConflictReasonDuplicateLang,
		Candidates: "[]",
	}).Error)

	_, err := f.mutation.SetMediaDescription(ownerCtx, f.media.ID, "ru", "Текст", 1)
	require.ErrorIs(t, err, metadata.ErrDuplicateLangConflict)

	view, err := f.query.MediaMetadata(metadataTestContext(f.reader), f.media.ID)
	require.NoError(t, err)
	require.Equal(t, 1, view.Revision)
	require.Len(t, view.Conflicts, 1)
	require.Equal(t, metadata.ConflictFieldDescription, view.Conflicts[0].Field)
	require.Equal(t, "ru", view.Conflicts[0].Lang)
	require.Equal(t, metadata.ConflictReasonDuplicateLang, view.Conflicts[0].Reason)

	view, err = f.mutation.SetMediaDescription(ownerCtx, f.media.ID, "en", "English", 1)
	require.NoError(t, err)
	require.Equal(t, 2, view.Revision)
	require.Equal(t, string(models.MetadataSyncConflict), view.SyncStatus)
	require.Len(t, view.Descriptions, 1)
	require.Len(t, view.Conflicts, 1)

	view, err = f.mutation.SetMediaTags(ownerCtx, f.media.ID, []string{"tag"}, 2)
	require.NoError(t, err)
	require.Equal(t, 3, view.Revision)
	require.Equal(t, string(models.MetadataSyncConflict), view.SyncStatus)
	require.Len(t, view.Tags, 1)
	require.Len(t, view.Conflicts, 1)
}
