package actions

import (
	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/pkg/errors"
	"gorm.io/gorm"
)

func MyAlbums(db *gorm.DB, user *models.User, order *models.Ordering, paginate *models.Pagination,
	onlyRoot *bool, showEmpty *bool, onlyWithFavorites *bool) ([]*models.Album, error) {

	accessibleIDs, err := authorization.NewService(db).AccessibleAlbumIDs(user, authorization.PermissionRead)
	if err != nil {
		return nil, err
	}
	if len(accessibleIDs) == 0 {
		return []*models.Album{}, nil
	}

	var accessibleAlbums []*models.Album
	if err := db.Where("id IN ?", accessibleIDs).Find(&accessibleAlbums).Error; err != nil {
		return nil, err
	}
	if len(accessibleAlbums) == 0 {
		return []*models.Album{}, nil
	}

	query := db.Model(models.Album{}).Where("id IN ?", accessibleIDs)

	if onlyRoot != nil && *onlyRoot {
		singleRootAlbumID := getSingleRootAlbumID(accessibleAlbums)

		if singleRootAlbumID != -1 && len(accessibleAlbums) > 1 {
			query = query.Where("parent_album_id = ?", singleRootAlbumID)
		} else {
			query = query.Where("parent_album_id IS NULL OR parent_album_id NOT IN ?", accessibleIDs)
		}
	}

	query = favoritesQuery(showEmpty, db, onlyWithFavorites, user, query)

	query = models.FormatSQL(query, order, paginate)

	var albums []*models.Album
	if err := query.Find(&albums).Error; err != nil {
		return nil, err
	}

	return albums, nil
}

func getSingleRootAlbumID(albums []*models.Album) int {
	var singleRootAlbumID int = -1
	for _, album := range albums {
		if album.ParentAlbumID == nil {
			if singleRootAlbumID == -1 {
				singleRootAlbumID = album.ID
			} else {
				singleRootAlbumID = -1
				break
			}
		}
	}
	return singleRootAlbumID
}

func favoritesQuery(showEmpty *bool, db *gorm.DB, onlyWithFavorites *bool, user *models.User, query *gorm.DB) *gorm.DB {
	if showEmpty == nil || !*showEmpty {
		subQuery := db.Model(&models.Media{}).Where("album_id = albums.id")

		if onlyWithFavorites != nil && *onlyWithFavorites {
			favoritesSubquery := db.
				Model(&models.UserMediaData{UserID: user.ID}).
				Where("user_media_data.media_id = media.id").
				Where("user_media_data.favorite = true")

			subQuery = subQuery.Where("EXISTS (?)", favoritesSubquery)
		}

		query = query.Where("EXISTS (?)", subQuery)
	}
	return query
}

func Album(db *gorm.DB, user *models.User, id int) (*models.Album, error) {
	var album models.Album
	if err := db.First(&album, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("album not found")
		}
		return nil, err
	}

	allowed, err := authorization.NewService(db).Can(user, album.ID, authorization.PermissionRead)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, errors.New("forbidden")
	}

	return &album, nil
}

// albumAncestors returns the ancestors of an album, closest first.
//
// A recursive CTE gives no ordering guarantee, so the order comes from the
// paths: an album's path is its parent's path plus its own directory name, so
// an ancestor's path is a strict prefix of its descendant's and the closest
// ancestor has the longest one. Sorting on that needs no extra column in the
// recursion, which keeps its rows identical from lap to lap - and that is
// what lets UNION end a cyclic parent chain by deduplicating the repeats,
// with no depth limit.
func albumAncestors(db *gorm.DB, albumID int) ([]*models.Album, error) {
	var ancestors []*models.Album

	err := db.Raw(`
		WITH recursive path_albums AS (
			SELECT * FROM albums anchor WHERE anchor.id = ?
			UNION
			SELECT parent.* FROM path_albums child
				JOIN albums parent ON parent.id = child.parent_album_id
		)
		SELECT * FROM path_albums WHERE id != ? ORDER BY LENGTH(path) DESC
	`, albumID, albumID).Scan(&ancestors).Error

	return ancestors, err
}

func AlbumPath(db *gorm.DB, user *models.User, album *models.Album) ([]*models.Album, error) {
	service := authorization.NewService(db)
	allowed, err := service.Can(user, album.ID, authorization.PermissionRead)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return []*models.Album{}, nil
	}

	// The truncation below depends on seeing the closest ancestor first.
	albumPath, err := albumAncestors(db, album.ID)
	if err != nil {
		return nil, err
	}

	// albumPath runs closest-ancestor-first, root-last. Walk outward from
	// the album and stop at the first ancestor the user doesn't own:
	// everything from there to the root is dropped, while the closer
	// ancestors they do own are kept. Truncating from the root end instead
	// would throw away the whole breadcrumb as soon as the top of the tree
	// happens to be someone else's.
	visibleUpTo := len(albumPath)

	for i, ancestor := range albumPath {
		allowed, err := service.Can(user, ancestor.ID, authorization.PermissionRead)
		if err != nil {
			return nil, err
		}

		if !allowed {
			visibleUpTo = i

			break
		}
	}

	return albumPath[:visibleUpTo], nil
}

func SetAlbumCover(db *gorm.DB, user *models.User, mediaID int) (*models.Album, error) {
	if err := requireAdmin(user); err != nil {
		return nil, err
	}

	var media models.Media

	if err := db.First(&media, mediaID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("media not found")
		}
		return nil, err
	}

	var album models.Album

	if err := db.First(&album, media.AlbumID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("album not found")
		}
		return nil, err
	}

	allowed, err := authorization.NewService(db).Can(user, album.ID, authorization.PermissionWrite)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, errors.New("forbidden")
	}

	if err := db.Model(&album).Update("cover_id", mediaID).Error; err != nil {
		return nil, err
	}

	return &album, nil
}

func ResetAlbumCover(db *gorm.DB, user *models.User, albumID int) (*models.Album, error) {
	if err := requireAdmin(user); err != nil {
		return nil, err
	}

	var album models.Album
	if err := db.First(&album, albumID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("album not found")
		}
		return nil, err
	}

	allowed, err := authorization.NewService(db).Can(user, album.ID, authorization.PermissionWrite)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, errors.New("forbidden")
	}

	if err := db.Model(&album).Update("cover_id", nil).Error; err != nil {
		return nil, err
	}

	return &album, nil
}
