package resolvers

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/photoview/photoview/api/graphql/auth"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/stretchr/testify/require"
)

func TestSetFaceGroupAvatar(t *testing.T) {
	t.Run("sets avatar face belonging to the group", func(t *testing.T) {
		r, ctx, _ := setupFaceMutationTest(t)
		createFaceMutationFixtures(t, r)

		faces := []models.ImageFace{
			{Model: models.Model{ID: 1}, FaceGroupID: 1, MediaID: 1},
			{Model: models.Model{ID: 2}, FaceGroupID: 1, MediaID: 2},
			{Model: models.Model{ID: 3}, FaceGroupID: 2, MediaID: 3},
		}
		require.NoError(t, r.database.Create(&faces).Error)

		result, err := r.SetFaceGroupAvatar(ctx, 1, 2)
		require.NoError(t, err)
		require.NotNil(t, result)
		require.Equal(t, 1, result.ID)
		require.NotNil(t, result.AvatarImageFaceID)
		require.Equal(t, 2, *result.AvatarImageFaceID)

		var stored models.FaceGroup
		require.NoError(t, r.database.First(&stored, 1).Error)
		require.NotNil(t, stored.AvatarImageFaceID)
		require.Equal(t, 2, *stored.AvatarImageFaceID)

		faceGroupResolver := &faceGroupResolver{Resolver: r.Resolver}
		avatar, err := faceGroupResolver.AvatarImageFace(ctx, &stored)
		require.NoError(t, err)
		require.NotNil(t, avatar)
		require.Equal(t, 2, avatar.ID)
		require.Equal(t, 1, avatar.FaceGroupID)
	})

	t.Run("rejects a face from another group", func(t *testing.T) {
		r, ctx, _ := setupFaceMutationTest(t)
		createFaceMutationFixtures(t, r)

		faces := []models.ImageFace{
			{Model: models.Model{ID: 1}, FaceGroupID: 1, MediaID: 1},
			{Model: models.Model{ID: 2}, FaceGroupID: 1, MediaID: 2},
			{Model: models.Model{ID: 3}, FaceGroupID: 2, MediaID: 3},
		}
		require.NoError(t, r.database.Create(&faces).Error)

		_, err := r.SetFaceGroupAvatar(ctx, 1, 2)
		require.NoError(t, err)

		result, err := r.SetFaceGroupAvatar(ctx, 1, 3)
		require.Error(t, err)
		require.Nil(t, result)
		require.True(t, strings.Contains(err.Error(), "does not belong"))

		var stored models.FaceGroup
		require.NoError(t, r.database.First(&stored, 1).Error)
		require.NotNil(t, stored.AvatarImageFaceID)
		require.Equal(t, 2, *stored.AvatarImageFaceID)
	})

	t.Run("rejects a missing face", func(t *testing.T) {
		r, ctx, _ := setupFaceMutationTest(t)
		createFaceMutationFixtures(t, r)

		result, err := r.SetFaceGroupAvatar(ctx, 1, 999)
		require.Error(t, err)
		require.Nil(t, result)
		require.True(t, strings.Contains(err.Error(), "image face not found"))
	})

	t.Run("rejects non-admin users", func(t *testing.T) {
		r, _, _ := setupFaceMutationTest(t)
		createFaceMutationFixtures(t, r)
		_, nonAdminCtx := setupNonAdminUserWithAlbum(t, r)

		faces := []models.ImageFace{
			{Model: models.Model{ID: 1}, FaceGroupID: 1, MediaID: 1},
		}
		require.NoError(t, r.database.Create(&faces).Error)

		result, err := r.SetFaceGroupAvatar(nonAdminCtx, 1, 1)
		require.EqualError(t, err, "user must be admin")
		require.Nil(t, result)

		var stored models.FaceGroup
		require.NoError(t, r.database.First(&stored, 1).Error)
		require.Nil(t, stored.AvatarImageFaceID)
	})

	t.Run("rejects requests without a user", func(t *testing.T) {
		r, _, _ := setupFaceMutationTest(t)
		createFaceMutationFixtures(t, r)

		faces := []models.ImageFace{
			{Model: models.Model{ID: 1}, FaceGroupID: 1, MediaID: 1},
		}
		require.NoError(t, r.database.Create(&faces).Error)

		result, err := r.SetFaceGroupAvatar(context.Background(), 1, 1)
		require.EqualError(t, err, "unauthorized")
		require.Nil(t, result)
	})
}

func TestFaceGroupAvatarAccess(t *testing.T) {
	r, adminCtx, _ := setupFaceMutationTest(t)

	openAlbum := models.Album{Title: "Open avatar album", Path: "/avatar-access/open"}
	closedAlbum := models.Album{Title: "Closed avatar album", Path: "/avatar-access/closed"}
	require.NoError(t, r.database.Create(&openAlbum).Error)
	require.NoError(t, r.database.Create(&closedAlbum).Error)

	openMedia := models.Media{
		Title: "open.jpg", Path: "/avatar-access/open/open.jpg",
		AlbumID: openAlbum.ID, DateShot: time.Now().UTC(), Type: models.MediaTypePhoto,
	}
	closedMedia := models.Media{
		Title: "closed.jpg", Path: "/avatar-access/closed/closed.jpg",
		AlbumID: closedAlbum.ID, DateShot: time.Now().UTC(), Type: models.MediaTypePhoto,
	}
	require.NoError(t, r.database.Create(&openMedia).Error)
	require.NoError(t, r.database.Create(&closedMedia).Error)

	label := "Alice"
	group := models.FaceGroup{Label: &label}
	require.NoError(t, r.database.Create(&group).Error)

	openFace := models.ImageFace{FaceGroupID: group.ID, MediaID: openMedia.ID}
	closedFace := models.ImageFace{FaceGroupID: group.ID, MediaID: closedMedia.ID}
	require.NoError(t, r.database.Create(&openFace).Error)
	require.NoError(t, r.database.Create(&closedFace).Error)

	password := "5678"
	reader, err := models.RegisterUser(r.database, "avatar_reader", &password, false)
	require.NoError(t, err)
	require.NoError(t, r.database.Model(reader).Association("Albums").Append(&openAlbum))
	readerCtx := auth.AddUserToContext(context.Background(), reader)

	_, err = r.SetFaceGroupAvatar(adminCtx, group.ID, closedFace.ID)
	require.NoError(t, err)

	query := &queryResolver{Resolver: r.Resolver}
	faceGroupResolver := &faceGroupResolver{Resolver: r.Resolver}

	adminGroup, err := query.FaceGroup(adminCtx, group.ID)
	require.NoError(t, err)
	require.NotNil(t, adminGroup.AvatarImageFaceID)
	require.Equal(t, closedFace.ID, *adminGroup.AvatarImageFaceID)
	adminAvatar, err := faceGroupResolver.AvatarImageFace(adminCtx, adminGroup)
	require.NoError(t, err)
	require.NotNil(t, adminAvatar)
	require.Equal(t, closedFace.ID, adminAvatar.ID)

	readerGroup, err := query.FaceGroup(readerCtx, group.ID)
	require.NoError(t, err)
	require.NotNil(t, readerGroup.AvatarImageFaceID)
	require.Equal(t, closedFace.ID, *readerGroup.AvatarImageFaceID)

	readerAvatar, err := faceGroupResolver.AvatarImageFace(readerCtx, readerGroup)
	require.NoError(t, err)
	require.Nil(t, readerAvatar)
}

func TestFaceGroupAvatarLifecycle(t *testing.T) {
	t.Run("moving the avatar face clears the source group avatar", func(t *testing.T) {
		r, ctx, _ := setupFaceMutationTest(t)
		createFaceMutationFixtures(t, r)

		faces := []models.ImageFace{
			{Model: models.Model{ID: 1}, FaceGroupID: 1, MediaID: 1},
			{Model: models.Model{ID: 2}, FaceGroupID: 1, MediaID: 2},
			{Model: models.Model{ID: 3}, FaceGroupID: 2, MediaID: 3},
		}
		require.NoError(t, r.database.Create(&faces).Error)

		_, err := r.SetFaceGroupAvatar(ctx, 1, 1)
		require.NoError(t, err)
		_, err = r.SetFaceGroupAvatar(ctx, 2, 3)
		require.NoError(t, err)

		_, err = r.MoveImageFaces(ctx, []int{1}, 2)
		require.NoError(t, err)

		var sourceGroup, destGroup models.FaceGroup
		require.NoError(t, r.database.First(&sourceGroup, 1).Error)
		require.NoError(t, r.database.First(&destGroup, 2).Error)
		require.Nil(t, sourceGroup.AvatarImageFaceID)
		require.NotNil(t, destGroup.AvatarImageFaceID)
		require.Equal(t, 3, *destGroup.AvatarImageFaceID)
	})

	t.Run("detaching the avatar face clears the source group avatar", func(t *testing.T) {
		r, ctx, _ := setupFaceMutationTest(t)
		createFaceMutationFixtures(t, r)

		faces := []models.ImageFace{
			{Model: models.Model{ID: 1}, FaceGroupID: 1, MediaID: 1},
			{Model: models.Model{ID: 2}, FaceGroupID: 1, MediaID: 2},
		}
		require.NoError(t, r.database.Create(&faces).Error)

		_, err := r.SetFaceGroupAvatar(ctx, 1, 1)
		require.NoError(t, err)

		_, err = r.DetachImageFaces(ctx, []int{1})
		require.NoError(t, err)

		var sourceGroup models.FaceGroup
		require.NoError(t, r.database.First(&sourceGroup, 1).Error)
		require.Nil(t, sourceGroup.AvatarImageFaceID)
	})

	t.Run("combining groups keeps the destination avatar", func(t *testing.T) {
		r, ctx, _ := setupFaceMutationTest(t)
		createFaceMutationFixtures(t, r)

		faces := []models.ImageFace{
			{Model: models.Model{ID: 1}, FaceGroupID: 1, MediaID: 1},
			{Model: models.Model{ID: 2}, FaceGroupID: 1, MediaID: 2},
			{Model: models.Model{ID: 3}, FaceGroupID: 2, MediaID: 3},
		}
		require.NoError(t, r.database.Create(&faces).Error)

		_, err := r.SetFaceGroupAvatar(ctx, 1, 2)
		require.NoError(t, err)

		_, err = r.CombineFaceGroups(ctx, 1, []int{2})
		require.NoError(t, err)

		var destGroup models.FaceGroup
		require.NoError(t, r.database.First(&destGroup, 1).Error)
		require.NotNil(t, destGroup.AvatarImageFaceID)
		require.Equal(t, 2, *destGroup.AvatarImageFaceID)
	})

	t.Run("stale avatar reference falls back to no avatar", func(t *testing.T) {
		r, ctx, _ := setupFaceMutationTest(t)
		createFaceMutationFixtures(t, r)

		faces := []models.ImageFace{
			{Model: models.Model{ID: 1}, FaceGroupID: 1, MediaID: 1},
			{Model: models.Model{ID: 2}, FaceGroupID: 1, MediaID: 2},
		}
		require.NoError(t, r.database.Create(&faces).Error)

		staleID := 999
		require.NoError(t, r.database.Model(&models.FaceGroup{}).Where("id = ?", 1).Update("avatar_image_face_id", staleID).Error)

		var group models.FaceGroup
		require.NoError(t, r.database.First(&group, 1).Error)
		faceGroupResolver := &faceGroupResolver{Resolver: r.Resolver}
		avatar, err := faceGroupResolver.AvatarImageFace(ctx, &group)
		require.NoError(t, err)
		require.Nil(t, avatar)
	})
}
