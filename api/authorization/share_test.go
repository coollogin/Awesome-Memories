package authorization

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/utils"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func createTestMedia(t *testing.T, db *gorm.DB, albumID int, path string) models.Media {
	t.Helper()
	media := models.Media{
		Title:   path,
		Path:    path,
		AlbumID: albumID,
		Type:    models.MediaTypePhoto,
	}
	require.NoError(t, db.Create(&media).Error)
	return media
}

func TestValidateShareTokenRejectsNilNilAndDualScope(t *testing.T) {
	db := openTestDB(t)
	owner := createUser(t, db, "share-owner", false)
	album := createAlbum(t, db, "root", "/lib/root", nil)
	require.NoError(t, db.Model(owner).Association("Albums").Append(&album))
	media := createTestMedia(t, db, album.ID, "/lib/root/pic.jpg")

	nilNil := models.ShareToken{Value: "nilnil00", OwnerID: owner.ID}
	dual := models.ShareToken{Value: "dualscope", OwnerID: owner.ID, AlbumID: &album.ID, MediaID: &media.ID}
	require.NoError(t, db.Create(&nilNil).Error)
	require.NoError(t, db.Create(&dual).Error)

	service := NewService(db)
	for _, value := range []string{"", nilNil.Value, dual.Value, "missing-token"} {
		state, err := service.ValidateShareToken(value, time.Now().UTC())
		require.Nil(t, state)
		require.ErrorIs(t, err, ErrShareInvalid, "value %q", value)
	}
}

func TestValidateShareTokenRequiresOwnerShareAndUnexpired(t *testing.T) {
	db := openTestDB(t)
	owner := createUser(t, db, "share-owner", false)
	admin := createUser(t, db, "share-admin", true)
	album := createAlbum(t, db, "root", "/lib/root", nil)
	require.NoError(t, db.Model(owner).Association("Albums").Append(&album))
	now := time.Now().UTC()

	legacy := models.ShareToken{Value: "legacy8c", OwnerID: owner.ID, AlbumID: &album.ID}
	require.NoError(t, db.Create(&legacy).Error)
	state, err := NewService(db).ValidateShareToken(legacy.Value, now)
	require.NoError(t, err)
	require.Equal(t, album.ID, state.ScopeAlbumID)
	require.Equal(t, owner.ID, state.Owner.ID)

	expiredAt := now.Add(-time.Minute)
	expired := models.ShareToken{Value: "expired0", OwnerID: owner.ID, AlbumID: &album.ID, Expire: &expiredAt}
	require.NoError(t, db.Create(&expired).Error)
	state, err = NewService(db).ValidateShareToken(expired.Value, now)
	require.Nil(t, state)
	require.ErrorIs(t, err, ErrShareInvalid)
	require.ErrorIs(t, err, ErrShareExpired)

	createEntry(t, db, album.ID, owner.ID, PermissionRead, PermissionShare)
	state, err = NewService(db).ValidateShareToken(legacy.Value, now)
	require.Nil(t, state)
	require.ErrorIs(t, err, ErrShareInvalid)

	createEntry(t, db, album.ID, admin.ID, 0, PermissionShare)
	adminToken := models.ShareToken{Value: "admin-token-value", OwnerID: admin.ID, AlbumID: &album.ID}
	require.NoError(t, db.Create(&adminToken).Error)
	state, err = NewService(db).ValidateShareToken(adminToken.Value, now)
	require.NoError(t, err)
	require.Equal(t, admin.ID, state.Owner.ID)

	revokedOwner := createUser(t, db, "revoked-owner", false)
	revokedToken := models.ShareToken{Value: "revoked-token-value", OwnerID: revokedOwner.ID, AlbumID: &album.ID}
	require.NoError(t, db.Create(&revokedToken).Error)
	state, err = NewService(db).ValidateShareToken(revokedToken.Value, now)
	require.Nil(t, state)
	require.ErrorIs(t, err, ErrShareInvalid)
}

func TestCanShareTokenScopeAndDelegatedPermissions(t *testing.T) {
	db := openTestDB(t)
	now := time.Now().UTC()

	owner := createUser(t, db, "existing-owner", false)
	root := createAlbum(t, db, "root", "/lib/root", nil)
	child := createAlbum(t, db, "child", "/lib/root/child", &root)
	sibling := createAlbum(t, db, "sibling", "/lib/sibling", nil)
	require.NoError(t, db.Model(owner).Association("Albums").Append(&root))
	media := createTestMedia(t, db, root.ID, "/lib/root/pic.jpg")
	childMedia := createTestMedia(t, db, child.ID, "/lib/root/child/pic.jpg")
	otherMedia := createTestMedia(t, db, sibling.ID, "/lib/sibling/pic.jpg")
	createEntry(t, db, child.ID, owner.ID, 0, PermissionRead|PermissionDownload)

	albumToken := models.ShareToken{Value: "album-token-value", OwnerID: owner.ID, AlbumID: &root.ID}
	require.NoError(t, db.Create(&albumToken).Error)
	service := NewService(db)
	albumAccess, err := service.ValidateShareToken(albumToken.Value, now)
	require.NoError(t, err)

	allowed, err := service.CanShareToken(albumAccess, root.ID, &media.ID, PermissionRead)
	require.NoError(t, err)
	require.True(t, allowed)
	allowed, err = service.CanShareToken(albumAccess, child.ID, &childMedia.ID, PermissionRead)
	require.NoError(t, err)
	require.False(t, allowed)
	allowed, err = service.CanShareToken(albumAccess, child.ID, &childMedia.ID, PermissionDownload)
	require.NoError(t, err)
	require.False(t, allowed)
	allowed, err = service.CanShareToken(albumAccess, sibling.ID, &otherMedia.ID, PermissionRead)
	require.NoError(t, err)
	require.False(t, allowed)
	allowed, err = service.CanShareToken(albumAccess, child.ID, &media.ID, PermissionRead)
	require.NoError(t, err)
	require.False(t, allowed)

	// A write/share/manage right held by the owner is never delegated to a share token.
	allOwner := createUser(t, db, "all-owner", false)
	allRoot := createAlbum(t, db, "all-root", "/lib/all-root", nil)
	allMedia := createTestMedia(t, db, allRoot.ID, "/lib/all-root/pic.jpg")
	createEntry(t, db, allRoot.ID, allOwner.ID, PermissionAll, 0)
	allToken := models.ShareToken{Value: "all-token-value", OwnerID: allOwner.ID, AlbumID: &allRoot.ID}
	require.NoError(t, db.Create(&allToken).Error)
	allAccess, err := service.ValidateShareToken(allToken.Value, now)
	require.NoError(t, err)
	for _, perm := range []Permission{PermissionRead, PermissionDownload} {
		allowed, err = service.CanShareToken(allAccess, allRoot.ID, &allMedia.ID, perm)
		require.NoError(t, err)
		require.True(t, allowed)
	}
	for _, perm := range []Permission{PermissionWrite, PermissionShare, PermissionManage, PermissionRead | PermissionDownload} {
		allowed, err = service.CanShareToken(allAccess, allRoot.ID, &allMedia.ID, perm)
		require.NoError(t, err)
		require.False(t, allowed)
	}

	// Download is delegated only when the owner still has download.
	readShareOwner := createUser(t, db, "read-share-owner", false)
	readAlbum := createAlbum(t, db, "read-album", "/lib/read-album", nil)
	readMedia := createTestMedia(t, db, readAlbum.ID, "/lib/read-album/pic.jpg")
	createEntry(t, db, readAlbum.ID, readShareOwner.ID, PermissionRead|PermissionShare, 0)
	readToken := models.ShareToken{Value: "read-token-value", OwnerID: readShareOwner.ID, AlbumID: &readAlbum.ID}
	require.NoError(t, db.Create(&readToken).Error)
	readAccess, err := service.ValidateShareToken(readToken.Value, now)
	require.NoError(t, err)
	allowed, err = service.CanShareToken(readAccess, readAlbum.ID, &readMedia.ID, PermissionRead)
	require.NoError(t, err)
	require.True(t, allowed)
	allowed, err = service.CanShareToken(readAccess, readAlbum.ID, &readMedia.ID, PermissionDownload)
	require.NoError(t, err)
	require.False(t, allowed)

	// Media tokens authorize only their exact media inside the scope album.
	mediaToken := models.ShareToken{Value: "media-token-value", OwnerID: owner.ID, MediaID: &media.ID}
	require.NoError(t, db.Create(&mediaToken).Error)
	mediaAccess, err := service.ValidateShareToken(mediaToken.Value, now)
	require.NoError(t, err)
	allowed, err = service.CanShareToken(mediaAccess, root.ID, &media.ID, PermissionRead)
	require.NoError(t, err)
	require.True(t, allowed)
	allowed, err = service.CanShareToken(mediaAccess, root.ID, &childMedia.ID, PermissionRead)
	require.NoError(t, err)
	require.False(t, allowed)
	allowed, err = service.CanShareToken(mediaAccess, child.ID, &media.ID, PermissionRead)
	require.NoError(t, err)
	require.False(t, allowed)
}

func TestGenerateShareTokenEntropy(t *testing.T) {
	first, err := utils.GenerateShareToken()
	require.NoError(t, err)
	second, err := utils.GenerateShareToken()
	require.NoError(t, err)

	require.NotEqual(t, first, second)
	require.Len(t, first, 43)
	require.NotContains(t, first, "=")
	require.False(t, strings.ContainsAny(first, "+/"))
	decoded, err := base64.RawURLEncoding.DecodeString(first)
	require.NoError(t, err)
	require.Len(t, decoded, 32)

	// CheckSharePassword treats an unprotected token as open and protects hashed tokens.
	hashed, err := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.MinCost)
	require.NoError(t, err)
	hashedPassword := string(hashed)
	token := models.ShareToken{Password: &hashedPassword}
	ok, err := CheckSharePassword(&token, "wrong")
	require.NoError(t, err)
	require.False(t, ok)
	ok, err = CheckSharePassword(&token, "secret")
	require.NoError(t, err)
	require.True(t, ok)
	unprotected := models.ShareToken{}
	ok, err = CheckSharePassword(&unprotected, "")
	require.NoError(t, err)
	require.True(t, ok)
}
