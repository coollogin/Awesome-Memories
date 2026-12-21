package resolvers

import (
	"context"
	"errors"

	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/graphql/auth"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/scanner/face_detection"
)

func (r *queryResolver) faceGroupsForUser(ctx context.Context, paginate *models.Pagination, hidden bool) ([]*models.FaceGroup, error) {
	db := r.DB(ctx)
	user := auth.UserFromContext(ctx)
	if user == nil {
		return nil, errors.New("unauthorized")
	}

	if face_detection.GlobalFaceDetector == nil {
		return nil, ErrFaceDetectorNotInitialized
	}

	readAlbumIDs, err := r.ACL(ctx).AccessibleAlbumIDs(user, authorization.PermissionRead)
	if err != nil {
		return nil, err
	}
	if len(readAlbumIDs) == 0 {
		return []*models.FaceGroup{}, nil
	}

	if !user.Admin && hidden {
		return []*models.FaceGroup{}, nil
	}

	faceGroupQuery := db.
		Joins("JOIN image_faces ON image_faces.face_group_id = face_groups.id").
		Where("face_groups.hidden = ?", hidden).
		Where("image_faces.media_id IN (?)",
			db.Select("media.id").Table("media").Where("media.album_id IN ?", readAlbumIDs)).
		Group("image_faces.face_group_id").
		Group("face_groups.id").
		Order("CASE WHEN label IS NULL THEN 1 ELSE 0 END").
		Order("COUNT(image_faces.id) DESC")

	if !user.Admin {
		faceGroupQuery = faceGroupQuery.Where("face_groups.label IS NOT NULL")
	}

	faceGroupQuery = models.FormatSQL(faceGroupQuery, nil, paginate)

	var faceGroups []*models.FaceGroup
	if err := faceGroupQuery.Find(&faceGroups).Error; err != nil {
		return nil, err
	}

	return faceGroups, nil
}
