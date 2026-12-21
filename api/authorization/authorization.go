package authorization

import (
	"github.com/photoview/photoview/api/graphql/models"
	"gorm.io/gorm"
)

type Authorizer interface {
	CanReadAlbum(user *models.User, album *models.Album) (bool, error)
	CanDownloadAlbum(user *models.User, album *models.Album) (bool, error)
	AccessibleTopLevelAlbums(user *models.User) ([]models.Album, error)
	AccessibleTopLevelAlbumsFor(user *models.User, perm Permission) ([]models.Album, error)
	AccessibleAlbumIDs(user *models.User) ([]int, error)
	CanReadMedia(user *models.User, media *models.Media) (bool, error)
}

type ServiceAuthorizer struct {
	Service *Service
}

func NewAuthorizer(db *gorm.DB) ServiceAuthorizer {
	return ServiceAuthorizer{Service: NewService(db)}
}

func (a ServiceAuthorizer) CanReadAlbum(user *models.User, album *models.Album) (bool, error) {
	if album == nil {
		return false, nil
	}
	return a.Service.Can(user, album.ID, PermissionRead)
}

func (a ServiceAuthorizer) CanDownloadAlbum(user *models.User, album *models.Album) (bool, error) {
	if album == nil {
		return false, nil
	}
	return a.Service.Can(user, album.ID, PermissionDownload)
}

func (a ServiceAuthorizer) AccessibleTopLevelAlbums(user *models.User) ([]models.Album, error) {
	return a.Service.AccessibleTopLevelAlbums(user, PermissionRead)
}

func (a ServiceAuthorizer) AccessibleTopLevelAlbumsFor(user *models.User, perm Permission) ([]models.Album, error) {
	return a.Service.AccessibleTopLevelAlbums(user, perm)
}

func (a ServiceAuthorizer) AccessibleAlbumIDs(user *models.User) ([]int, error) {
	return a.Service.AccessibleAlbumIDs(user, PermissionRead)
}

func (a ServiceAuthorizer) CanReadMedia(user *models.User, media *models.Media) (bool, error) {
	return a.Service.CanMedia(user, media, PermissionRead)
}

var _ Authorizer = ServiceAuthorizer{}
