package resolvers

import (
	"context"
	"testing"
	"time"

	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/graphql/auth"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/scanner/face_detection"
	"github.com/photoview/photoview/api/test_utils"
	"github.com/stretchr/testify/require"
)

type aclEnforcementFixtures struct {
	resolver *Resolver
	query    *queryResolver
	mutation *mutationResolver
}

func setupACLEnforcementResolvers(t *testing.T) aclEnforcementFixtures {
	t.Helper()
	db := test_utils.DatabaseTest(t)
	resolver := &Resolver{database: db}
	return aclEnforcementFixtures{
		resolver: resolver,
		query:    &queryResolver{Resolver: resolver},
		mutation: &mutationResolver{Resolver: resolver},
	}
}

func aclTestMedia(t *testing.T, fixtures aclEnforcementFixtures, albumID int, name string) models.Media {
	t.Helper()
	media := models.Media{
		Title:    name,
		Path:     "/acl/" + name,
		AlbumID:  albumID,
		DateShot: time.Now().UTC(),
		Type:     models.MediaTypePhoto,
	}
	require.NoError(t, fixtures.resolver.database.Create(&media).Error)
	return media
}

func aclTestMediaURL(t *testing.T, fixtures aclEnforcementFixtures, mediaID int, name string, purpose models.MediaPurpose) {
	t.Helper()
	url := models.MediaURL{
		MediaID:     mediaID,
		MediaName:   name,
		Width:       100,
		Height:      100,
		Purpose:     purpose,
		ContentType: "image/jpeg",
		FileSize:    1024,
	}
	require.NoError(t, fixtures.resolver.database.Create(&url).Error)
}

func TestGeoJSONAndMediaQueriesRespectACL(t *testing.T) {
	fixtures := setupACLEnforcementResolvers(t)
	db := fixtures.resolver.database

	alice, err := models.RegisterUser(db, "geo_alice", nil, false)
	require.NoError(t, err)
	bob, err := models.RegisterUser(db, "geo_bob", nil, false)
	require.NoError(t, err)
	admin, err := models.RegisterUser(db, "geo_admin", nil, true)
	require.NoError(t, err)

	root := models.Album{Title: "root", Path: "/acl/root"}
	require.NoError(t, db.Create(&root).Error)
	child := models.Album{Title: "child", Path: "/acl/root/child", ParentAlbumID: &root.ID}
	require.NoError(t, db.Create(&child).Error)
	require.NoError(t, db.Model(alice).Association("Albums").Append(&root))
	require.NoError(t, db.Create(&models.AlbumACLEntry{
		AlbumID: child.ID, UserID: &alice.ID, DenyMask: int(authorization.PermissionRead),
	}).Error)

	rootMedia := aclTestMedia(t, fixtures, root.ID, "root.jpg")
	childMedia := aclTestMedia(t, fixtures, child.ID, "child.jpg")
	aclTestMediaURL(t, fixtures, rootMedia.ID, "root_thumb.jpg", models.PhotoThumbnail)
	aclTestMediaURL(t, fixtures, childMedia.ID, "child_thumb.jpg", models.PhotoThumbnail)

	lat, lon := 10.0, 20.0
	rootExif := models.MediaEXIF{GPSLatitude: &lat, GPSLongitude: &lon}
	require.NoError(t, db.Create(&rootExif).Error)
	childExif := models.MediaEXIF{GPSLatitude: &lat, GPSLongitude: &lon}
	require.NoError(t, db.Create(&childExif).Error)
	require.NoError(t, db.Model(&rootMedia).Update("exif_id", rootExif.ID).Error)
	require.NoError(t, db.Model(&childMedia).Update("exif_id", childExif.ID).Error)

	aliceCtx := auth.AddUserToContext(context.Background(), alice)
	bobCtx := auth.AddUserToContext(context.Background(), bob)
	adminCtx := auth.AddUserToContext(context.Background(), admin)

	result, err := fixtures.query.MyMediaGeoJSON(aliceCtx)
	require.NoError(t, err)
	aliceGeo, ok := result.(geoJSONFeatureCollection)
	require.True(t, ok)
	require.Len(t, aliceGeo.Features, 1)
	properties, ok := aliceGeo.Features[0].Properties.(geoJSONMediaProperties)
	require.True(t, ok)
	require.Equal(t, rootMedia.ID, properties.MediaID)

	result, err = fixtures.query.MyMediaGeoJSON(adminCtx)
	require.NoError(t, err)
	adminGeo, ok := result.(geoJSONFeatureCollection)
	require.True(t, ok)
	require.Len(t, adminGeo.Features, 2)

	result, err = fixtures.query.MyMediaGeoJSON(bobCtx)
	require.NoError(t, err)
	bobGeo, ok := result.(geoJSONFeatureCollection)
	require.True(t, ok)
	require.Empty(t, bobGeo.Features)

	mediaList, err := fixtures.query.MediaList(aliceCtx, []int{rootMedia.ID, childMedia.ID})
	require.NoError(t, err)
	require.Len(t, mediaList, 1)
	require.Equal(t, rootMedia.ID, mediaList[0].ID)

	media, err := fixtures.query.Media(aliceCtx, childMedia.ID, nil)
	require.EqualError(t, err, "forbidden")
	require.Nil(t, media)

	album, err := fixtures.query.Album(aliceCtx, child.ID, nil)
	require.EqualError(t, err, "forbidden")
	require.Nil(t, album)
	album, err = fixtures.query.Album(aliceCtx, root.ID, nil)
	require.NoError(t, err)
	require.Equal(t, root.ID, album.ID)

	albums := &albumResolver{Resolver: fixtures.resolver}
	subAlbums, err := albums.SubAlbums(aliceCtx, &root, nil, nil)
	require.NoError(t, err)
	require.Empty(t, subAlbums)
	adminSubAlbums, err := albums.SubAlbums(adminCtx, &root, nil, nil)
	require.NoError(t, err)
	require.Len(t, adminSubAlbums, 1)
	require.Equal(t, child.ID, adminSubAlbums[0].ID)

	rootMediaList, err := albums.Media(aliceCtx, &root, nil, nil, nil)
	require.NoError(t, err)
	require.Len(t, rootMediaList, 1)
	require.Equal(t, rootMedia.ID, rootMediaList[0].ID)
}

func TestMediaNestedChecksACL(t *testing.T) {
	fixtures := setupACLEnforcementResolvers(t)
	db := fixtures.resolver.database

	owner, err := models.RegisterUser(db, "nested_owner", nil, false)
	require.NoError(t, err)
	reader, err := models.RegisterUser(db, "nested_reader", nil, false)
	require.NoError(t, err)
	admin, err := models.RegisterUser(db, "nested_admin", nil, true)
	require.NoError(t, err)

	root := models.Album{Title: "root", Path: "/acl/nested/root"}
	require.NoError(t, db.Create(&root).Error)
	require.NoError(t, db.Model(owner).Association("Albums").Append(&root))
	media := aclTestMedia(t, fixtures, root.ID, "photo.jpg")
	aclTestMediaURL(t, fixtures, media.ID, "photo_original.jpg", models.MediaOriginal)
	aclTestMediaURL(t, fixtures, media.ID, "photo_thumb.jpg", models.PhotoThumbnail)
	aclTestMediaURL(t, fixtures, media.ID, "photo_large.jpg", models.PhotoHighRes)

	entry := models.AlbumACLEntry{
		AlbumID: root.ID, UserID: &reader.ID, AllowMask: int(authorization.PermissionRead),
	}
	require.NoError(t, db.Create(&entry).Error)
	readerCtx := auth.AddUserToContext(context.Background(), reader)
	ownerCtx := auth.AddUserToContext(context.Background(), owner)
	adminCtx := auth.AddUserToContext(context.Background(), admin)

	loaded, err := fixtures.query.Media(readerCtx, media.ID, nil)
	require.NoError(t, err)
	require.Equal(t, media.ID, loaded.ID)

	mediaResolver := &mediaResolver{Resolver: fixtures.resolver}
	readerDownloads, err := mediaResolver.Downloads(readerCtx, &media)
	require.NoError(t, err)
	for _, download := range readerDownloads {
		require.NotEqual(t, "Original", download.Title)
	}
	require.NotEmpty(t, readerDownloads)

	ownerDownloads, err := mediaResolver.Downloads(ownerCtx, &media)
	require.NoError(t, err)
	ownerTitles := make([]string, 0, len(ownerDownloads))
	for _, download := range ownerDownloads {
		ownerTitles = append(ownerTitles, download.Title)
	}
	require.Contains(t, ownerTitles, "Original")

	favorite, err := fixtures.mutation.FavoriteMedia(readerCtx, media.ID, true)
	require.NoError(t, err)
	require.Equal(t, media.ID, favorite.ID)
	var favoriteData models.UserMediaData
	require.NoError(t, db.Where("user_id = ? AND media_id = ?", reader.ID, media.ID).First(&favoriteData).Error)
	require.True(t, favoriteData.Favorite)

	_, err = fixtures.mutation.SetAlbumCover(readerCtx, media.ID)
	require.EqualError(t, err, "user must be admin")
	_, err = fixtures.mutation.ResetAlbumCover(readerCtx, root.ID)
	require.EqualError(t, err, "user must be admin")
	_, err = fixtures.mutation.SetAlbumCover(ownerCtx, media.ID)
	require.EqualError(t, err, "user must be admin")
	_, err = fixtures.mutation.ResetAlbumCover(ownerCtx, root.ID)
	require.EqualError(t, err, "user must be admin")

	var unchanged models.Album
	require.NoError(t, db.First(&unchanged, root.ID).Error)
	require.Nil(t, unchanged.CoverID)

	require.NoError(t, db.Model(&entry).
		Update("allow_mask", int(authorization.PermissionRead|authorization.PermissionWrite)).Error)
	_, err = fixtures.mutation.SetAlbumCover(readerCtx, media.ID)
	require.EqualError(t, err, "user must be admin")
	_, err = fixtures.mutation.ResetAlbumCover(readerCtx, root.ID)
	require.EqualError(t, err, "user must be admin")

	updated, err := fixtures.mutation.SetAlbumCover(adminCtx, media.ID)
	require.NoError(t, err)
	require.NotNil(t, updated.CoverID)
	require.Equal(t, media.ID, *updated.CoverID)
	reset, err := fixtures.mutation.ResetAlbumCover(adminCtx, root.ID)
	require.NoError(t, err)
	require.Nil(t, reset.CoverID)
}

func TestFacesResolversRespectACL(t *testing.T) {
	test_utils.FilesystemTest(t)
	fixtures := setupACLEnforcementResolvers(t)
	db := fixtures.resolver.database
	previousDetector := face_detection.GlobalFaceDetector
	require.NoError(t, face_detection.InitializeFaceDetector(db))
	if face_detection.GlobalFaceDetector == nil {
		face_detection.GlobalFaceDetector = &hiddenResolverFaceDetector{}
	}
	t.Cleanup(func() { face_detection.GlobalFaceDetector = previousDetector })

	owner, err := models.RegisterUser(db, "face_owner", nil, false)
	require.NoError(t, err)
	reader, err := models.RegisterUser(db, "face_reader", nil, false)
	require.NoError(t, err)

	root := models.Album{Title: "root", Path: "/acl/faces/root"}
	require.NoError(t, db.Create(&root).Error)
	child := models.Album{Title: "child", Path: "/acl/faces/root/child", ParentAlbumID: &root.ID}
	require.NoError(t, db.Create(&child).Error)
	require.NoError(t, db.Model(owner).Association("Albums").Append(&root))

	openMedia := aclTestMedia(t, fixtures, root.ID, "open.jpg")
	closedMedia := aclTestMedia(t, fixtures, child.ID, "closed.jpg")

	openLabel := "Open Person"
	closedLabel := "Closed Person"
	mixedLabel := "Mixed Person"
	openGroup := models.FaceGroup{Label: &openLabel}
	closedGroup := models.FaceGroup{Label: &closedLabel}
	mixedGroup := models.FaceGroup{Label: &mixedLabel}
	require.NoError(t, db.Create(&openGroup).Error)
	require.NoError(t, db.Create(&closedGroup).Error)
	require.NoError(t, db.Create(&mixedGroup).Error)

	openFace := models.ImageFace{FaceGroupID: openGroup.ID, MediaID: openMedia.ID}
	closedFace := models.ImageFace{FaceGroupID: closedGroup.ID, MediaID: closedMedia.ID}
	mixedOpenFace := models.ImageFace{FaceGroupID: mixedGroup.ID, MediaID: openMedia.ID}
	mixedClosedFace := models.ImageFace{FaceGroupID: mixedGroup.ID, MediaID: closedMedia.ID}
	require.NoError(t, db.Create(&openFace).Error)
	require.NoError(t, db.Create(&closedFace).Error)
	require.NoError(t, db.Create(&mixedOpenFace).Error)
	require.NoError(t, db.Create(&mixedClosedFace).Error)

	readerEntry := models.AlbumACLEntry{
		AlbumID: root.ID, UserID: &reader.ID, AllowMask: int(authorization.PermissionRead),
	}
	require.NoError(t, db.Create(&readerEntry).Error)
	require.NoError(t, db.Create(&models.AlbumACLEntry{
		AlbumID: child.ID, UserID: &reader.ID, DenyMask: int(authorization.PermissionRead),
	}).Error)

	readerCtx := auth.AddUserToContext(context.Background(), reader)

	faceGroups, err := fixtures.query.MyFaceGroups(readerCtx, nil)
	require.NoError(t, err)
	groupIDs := make([]int, 0, len(faceGroups))
	for _, group := range faceGroups {
		groupIDs = append(groupIDs, group.ID)
	}
	require.ElementsMatch(t, []int{openGroup.ID, mixedGroup.ID}, groupIDs)
	require.NotContains(t, groupIDs, closedGroup.ID)

	_, err = fixtures.query.FaceGroup(readerCtx, closedGroup.ID)
	require.EqualError(t, err, "forbidden")
	allowedGroup, err := fixtures.query.FaceGroup(readerCtx, openGroup.ID)
	require.NoError(t, err)
	require.Equal(t, openGroup.ID, allowedGroup.ID)

	groupResolver := &faceGroupResolver{Resolver: fixtures.resolver}
	mixedFaces, err := groupResolver.ImageFaces(readerCtx, &models.FaceGroup{Model: models.Model{ID: mixedGroup.ID}}, nil)
	require.NoError(t, err)
	require.Len(t, mixedFaces, 1)
	require.Equal(t, mixedOpenFace.ID, mixedFaces[0].ID)
	mixedCount, err := groupResolver.ImageFaceCount(readerCtx, &models.FaceGroup{Model: models.Model{ID: mixedGroup.ID}})
	require.NoError(t, err)
	require.Equal(t, 1, mixedCount)

	closedFaces, err := groupResolver.ImageFaces(readerCtx, &models.FaceGroup{Model: models.Model{ID: closedGroup.ID}}, nil)
	require.NoError(t, err)
	require.Empty(t, closedFaces)
	closedCount, err := groupResolver.ImageFaceCount(readerCtx, &models.FaceGroup{Model: models.Model{ID: closedGroup.ID}})
	require.NoError(t, err)
	require.Equal(t, 0, closedCount)

	imageFaceResolver := &imageFaceResolver{Resolver: fixtures.resolver}
	deniedMedia, err := imageFaceResolver.Media(readerCtx, &models.ImageFace{MediaID: closedMedia.ID})
	require.EqualError(t, err, "forbidden")
	require.Nil(t, deniedMedia)
	allowedMedia, err := imageFaceResolver.Media(readerCtx, &models.ImageFace{MediaID: openMedia.ID})
	require.NoError(t, err)
	require.Equal(t, openMedia.ID, allowedMedia.ID)

	label := "Family"
	_, err = fixtures.mutation.SetFaceGroupLabel(readerCtx, openGroup.ID, &label)
	require.EqualError(t, err, "user must be admin")
	_, err = fixtures.mutation.DetachImageFaces(readerCtx, []int{openFace.ID})
	require.EqualError(t, err, "user must be admin")

	require.NoError(t, db.Model(&readerEntry).
		Update("allow_mask", int(authorization.PermissionRead|authorization.PermissionWrite)).Error)
	_, err = fixtures.mutation.SetFaceGroupLabel(readerCtx, openGroup.ID, &label)
	require.EqualError(t, err, "user must be admin")
	var storedGroup models.FaceGroup
	require.NoError(t, db.First(&storedGroup, openGroup.ID).Error)
	require.NotNil(t, storedGroup.Label)
	require.Equal(t, openLabel, *storedGroup.Label)
}
