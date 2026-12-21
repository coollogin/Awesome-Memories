package actions

import (
	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/graphql/models"
	"gorm.io/gorm"
)

func MyMedia(db *gorm.DB, user *models.User, order *models.Ordering, paginate *models.Pagination) ([]*models.Media, error) {
	accessibleIDs, err := authorization.NewService(db).AccessibleAlbumIDs(user, authorization.PermissionRead)
	if err != nil {
		return nil, err
	}
	if len(accessibleIDs) == 0 {
		return []*models.Media{}, nil
	}

	query := db.Where("media.album_id IN ?", accessibleIDs)
	query = models.FormatSQL(query, order, paginate)

	var media []*models.Media
	if err := query.Find(&media).Error; err != nil {
		return nil, err
	}

	return media, nil
}
