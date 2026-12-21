package actions

import (
	"sort"
	"strings"

	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/pkg/errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func Search(db *gorm.DB, query string, user *models.User, limitMedia *int, limitAlbums *int, offsetMedia *int, offsetAlbums *int, albumID *int) (*models.SearchResult, error) {
	limitMediaInternal := 10
	limitAlbumsInternal := 10
	offsetMediaInternal := 0
	offsetAlbumsInternal := 0

	if limitMedia != nil {
		limitMediaInternal = *limitMedia
	}

	if limitAlbums != nil {
		limitAlbumsInternal = *limitAlbums
	}

	if offsetMedia != nil && *offsetMedia > 0 {
		offsetMediaInternal = *offsetMedia
	}

	if offsetAlbums != nil && *offsetAlbums > 0 {
		offsetAlbumsInternal = *offsetAlbums
	}

	wildQuery := "%" + strings.ToLower(query) + "%"
	result := models.SearchResult{
		Query:  query,
		Media:  []*models.Media{},
		Albums: []*models.Album{},
	}

	accessibleIDs, err := authorization.NewService(db).AccessibleAlbumIDs(user, authorization.PermissionRead)
	if err != nil {
		return nil, err
	}
	if len(accessibleIDs) == 0 {
		return &result, nil
	}
	if albumID != nil {
		accessibleIDs, err = scopedAccessibleAlbumIDs(db, accessibleIDs, *albumID)
		if err != nil {
			return nil, err
		}
		if len(accessibleIDs) == 0 {
			return &result, nil
		}
	}

	media := []*models.Media{}
	if limitMediaInternal > 0 {
		if db.Dialector.Name() == "sqlite" && !isASCII(query) {
			media, err = searchMediaUnicode(db, accessibleIDs, query, offsetMediaInternal, limitMediaInternal)
		} else {
			media, err = searchMediaSQL(db, accessibleIDs, wildQuery, offsetMediaInternal, limitMediaInternal)
		}
		if err != nil {
			return nil, err
		}
	}

	albums := []*models.Album{}
	if limitAlbumsInternal > 0 {
		err = db.Model(&models.Album{}).
			Where("albums.id IN ?", accessibleIDs).
			Where("albums.title LIKE ? OR albums.path LIKE ?", wildQuery, wildQuery).
			Clauses(clause.OrderBy{
				Expression: clause.Expr{
					SQL:                "(CASE WHEN albums.title LIKE ? THEN 2 WHEN albums.path LIKE ? THEN 1 END) DESC, albums.id ASC",
					Vars:               []interface{}{wildQuery, wildQuery},
					WithoutParentheses: true},
			}).
			Offset(offsetAlbumsInternal).
			Limit(limitAlbumsInternal).
			Find(&albums).Error

		if err != nil {
			return nil, errors.Wrapf(err, "searching albums")
		}
	}

	result.Media = media
	result.Albums = albums
	return &result, nil
}

func scopedAccessibleAlbumIDs(db *gorm.DB, accessibleIDs []int, albumID int) ([]int, error) {
	accessible := make(map[int]struct{}, len(accessibleIDs))
	for _, id := range accessibleIDs {
		accessible[id] = struct{}{}
	}
	if _, ok := accessible[albumID]; !ok {
		return []int{}, nil
	}

	children, err := models.GetChildrenFromAlbums(db, nil, []int{albumID})
	if err != nil {
		return nil, errors.Wrapf(err, "getting album descendants for search")
	}
	scopedIDs := make([]int, 0, len(children))
	for _, child := range children {
		if _, ok := accessible[child.ID]; ok {
			scopedIDs = append(scopedIDs, child.ID)
		}
	}
	return scopedIDs, nil
}

const (
	mediaTagExistsSQL  = "EXISTS (SELECT 1 FROM media_metadata_tags mt WHERE mt.media_id = media.id AND LOWER(mt.value) LIKE ?)"
	mediaDescExistsSQL = "EXISTS (SELECT 1 FROM media_metadata_descriptions md WHERE md.media_id = media.id AND LOWER(md.text) LIKE ?)"
	mediaWhereMatchSQL = "LOWER(media.title) LIKE ? OR LOWER(media.path) LIKE ? OR " + mediaTagExistsSQL + " OR " + mediaDescExistsSQL
	mediaRankOrderSQL  = "(CASE WHEN LOWER(media.title) LIKE ? THEN 4 WHEN LOWER(media.path) LIKE ? THEN 3 WHEN " + mediaTagExistsSQL + " THEN 2 WHEN " + mediaDescExistsSQL + " THEN 1 ELSE 0 END) DESC, media.id ASC"
)

func searchMediaSQL(db *gorm.DB, accessibleIDs []int, wildQuery string, offset int, limit int) ([]*models.Media, error) {
	media := []*models.Media{}
	if limit <= 0 {
		return media, nil
	}
	err := db.Model(&models.Media{}).
		Where("media.album_id IN ?", accessibleIDs).
		Where(mediaWhereMatchSQL, wildQuery, wildQuery, wildQuery, wildQuery).
		Clauses(clause.OrderBy{
			Expression: clause.Expr{
				SQL:                mediaRankOrderSQL,
				Vars:               []interface{}{wildQuery, wildQuery, wildQuery, wildQuery},
				WithoutParentheses: true},
		}).
		Offset(offset).
		Limit(limit).Find(&media).Error
	if err != nil {
		return nil, errors.Wrapf(err, "searching media")
	}
	return media, nil
}

func isASCII(value string) bool {
	for i := 0; i < len(value); i++ {
		if value[i] >= 0x80 {
			return false
		}
	}
	return true
}

func searchMediaUnicode(db *gorm.DB, accessibleIDs []int, query string, offset int, limit int) ([]*models.Media, error) {
	if limit <= 0 {
		return []*models.Media{}, nil
	}
	lowerQuery := strings.ToLower(query)
	var media []*models.Media
	if err := db.Model(&models.Media{}).
		Where("media.album_id IN ?", accessibleIDs).
		Order("media.id ASC").
		Find(&media).Error; err != nil {
		return nil, errors.Wrapf(err, "searching media")
	}
	if len(media) == 0 {
		return media, nil
	}

	mediaIDs := make([]int, len(media))
	for i, item := range media {
		mediaIDs[i] = item.ID
	}

	var tags []models.MediaMetadataTag
	if err := db.Where("media_id IN ?", mediaIDs).Find(&tags).Error; err != nil {
		return nil, errors.Wrapf(err, "searching media metadata tags")
	}
	tagMatches := make(map[int]bool)
	for _, tag := range tags {
		if strings.Contains(strings.ToLower(tag.Value), lowerQuery) {
			tagMatches[tag.MediaID] = true
		}
	}

	var descriptions []models.MediaMetadataDescription
	if err := db.Where("media_id IN ?", mediaIDs).Find(&descriptions).Error; err != nil {
		return nil, errors.Wrapf(err, "searching media metadata descriptions")
	}
	descriptionMatches := make(map[int]bool)
	for _, description := range descriptions {
		if strings.Contains(strings.ToLower(description.Text), lowerQuery) {
			descriptionMatches[description.MediaID] = true
		}
	}

	type rankedMedia struct {
		media *models.Media
		rank  int
	}
	ranked := make([]rankedMedia, 0, len(media))
	for _, item := range media {
		rank := mediaSearchRank(item, lowerQuery, tagMatches[item.ID], descriptionMatches[item.ID])
		if rank > 0 {
			ranked = append(ranked, rankedMedia{media: item, rank: rank})
		}
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		return ranked[i].rank > ranked[j].rank
	})
	if offset >= len(ranked) {
		return []*models.Media{}, nil
	}
	ranked = ranked[offset:]
	if len(ranked) > limit {
		ranked = ranked[:limit]
	}
	resultMedia := make([]*models.Media, len(ranked))
	for i, item := range ranked {
		resultMedia[i] = item.media
	}
	return resultMedia, nil
}

func mediaSearchRank(media *models.Media, lowerQuery string, tagMatch, descriptionMatch bool) int {
	switch {
	case strings.Contains(strings.ToLower(media.Title), lowerQuery):
		return 4
	case strings.Contains(strings.ToLower(media.Path), lowerQuery):
		return 3
	case tagMatch:
		return 2
	case descriptionMatch:
		return 1
	default:
		return 0
	}
}
