package actions

import (
	"errors"
	"time"

	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/graphql/auth"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/utils"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func AddMediaShare(db *gorm.DB, user *models.User, mediaID int, expire *time.Time, password *string, label *string) (*models.ShareToken,
	error) {
	if user == nil {
		return nil, auth.ErrUnauthorized
	}

	var media models.Media
	if err := db.Select("id", "album_id").Take(&media, mediaID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, auth.ErrUnauthorized
		}
		return nil, errors.New("failed to validate media owner with database")
	}

	allowed, err := authorization.NewService(db).Can(user, media.AlbumID, authorization.PermissionShare)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, auth.ErrUnauthorized
	}

	return createShareToken(db, user, &mediaID, nil, expire, password, label)
}

func AddAlbumShare(db *gorm.DB, user *models.User, albumID int, expire *time.Time, password *string, label *string) (*models.ShareToken,
	error) {
	if user == nil {
		return nil, auth.ErrUnauthorized
	}

	var album models.Album
	if err := db.Select("id").Take(&album, albumID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, auth.ErrUnauthorized
		}
		return nil, errors.New("failed to validate album owner with database")
	}

	allowed, err := authorization.NewService(db).Can(user, album.ID, authorization.PermissionShare)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, auth.ErrUnauthorized
	}

	return createShareToken(db, user, nil, &albumID, expire, password, label)
}

func createShareToken(db *gorm.DB, user *models.User, mediaID *int, albumID *int, expire *time.Time, password *string, label *string) (*models.ShareToken, error) {
	tokenValue, err := utils.GenerateShareToken()
	if err != nil {
		return nil, err
	}

	hashedPassword, err := hashSharePassword(password)
	if err != nil {
		return nil, err
	}

	shareToken := models.ShareToken{
		Value:    tokenValue,
		OwnerID:  user.ID,
		Label:    utils.SanitizeShareLabel(label),
		Expire:   expire,
		Password: hashedPassword,
		AlbumID:  albumID,
		MediaID:  mediaID,
	}

	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&shareToken).Error; err != nil {
			return errors.New("failed to insert new share token into database")
		}
		details := map[string]any{
			"share_id":  shareToken.ID,
			"protected": hashedPassword != nil,
		}
		if albumID != nil {
			details["album_id"] = *albumID
		}
		if mediaID != nil {
			details["media_id"] = *mediaID
		}
		if expire != nil {
			details["expire"] = expire.UTC().Format(time.RFC3339)
		}
		recorder := authorization.AuditRecorder{DB: db}
		if err := recorder.Record(tx, user, "share.create", "share", &shareToken.ID, "success", details); err != nil {
			return err
		}
		return recorder.RecordAdminBypass(tx, user, "share", &shareToken.ID, "share.create")
	})
	if err != nil {
		return nil, err
	}

	return &shareToken, nil
}

// ListAlbumShares returns share tokens for an album to principals with share or manage access.
//
// Share-token callers (user == nil) and unrelated users get an empty list so a
// valid album token cannot disclose sibling token values.
func ListAlbumShares(db *gorm.DB, user *models.User, albumID int) ([]*models.ShareToken, error) {
	if user == nil {
		return []*models.ShareToken{}, nil
	}
	service := authorization.NewService(db)
	canShare, err := service.Can(user, albumID, authorization.PermissionShare)
	if err != nil {
		return nil, err
	}
	canManage := false
	if !canShare {
		canManage, err = service.Can(user, albumID, authorization.PermissionManage)
		if err != nil {
			return nil, err
		}
	}
	if !canShare && !canManage {
		return []*models.ShareToken{}, nil
	}

	shareTokens := make([]*models.ShareToken, 0)
	if err := db.Where("album_id = ?", albumID).Order("id ASC").Find(&shareTokens).Error; err != nil {
		return nil, errors.New("failed to list album share tokens")
	}
	return shareTokens, nil
}

func DeleteShareToken(db *gorm.DB, user *models.User, tokenValue string) (*models.ShareToken, error) {
	token, err := getUserToken(db, user, tokenValue)
	if err != nil {
		return nil, err
	}
	tokenID := token.ID

	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(token).Error; err != nil {
			return errors.New("failed to delete share token from database")
		}
		details := map[string]any{"share_id": tokenID}
		if token.AlbumID != nil {
			details["album_id"] = *token.AlbumID
		}
		if token.MediaID != nil {
			details["media_id"] = *token.MediaID
		}
		recorder := authorization.AuditRecorder{DB: db}
		if err := recorder.Record(tx, user, "share.delete", "share", &tokenID, "success", details); err != nil {
			return err
		}
		return recorder.RecordAdminBypass(tx, user, "share", &tokenID, "share.delete")
	})
	if err != nil {
		return nil, err
	}

	return token, nil
}

func ProtectShareToken(db *gorm.DB, user *models.User, tokenValue string, password *string) (*models.ShareToken, error) {
	token, err := getUserToken(db, user, tokenValue)
	if err != nil {
		return nil, err
	}
	if err := requireTokenUpdateAccess(db, user, token); err != nil {
		return nil, err
	}

	hashedPassword, err := hashSharePassword(password)
	if err != nil {
		return nil, err
	}

	token.Password = hashedPassword
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(token).Error; err != nil {
			return errors.New("failed to update password for share token")
		}
		return recordShareUpdate(tx, db, user, token, "password")
	})
	if err != nil {
		return nil, err
	}
	return token, nil
}

func SetExpireShareToken(db *gorm.DB, user *models.User, tokenValue string, expire *time.Time) (*models.ShareToken, error) {
	token, err := getUserToken(db, user, tokenValue)
	if err != nil {
		return nil, err
	}
	if err := requireTokenUpdateAccess(db, user, token); err != nil {
		return nil, err
	}

	token.Expire = expire
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(token).Error; err != nil {
			return errors.New("failed to update the expiration date for share token")
		}
		return recordShareUpdate(tx, db, user, token, "expire")
	})
	if err != nil {
		return nil, err
	}
	return token, nil
}

func SetShareTokenLabel(db *gorm.DB, user *models.User, tokenValue string, label *string) (*models.ShareToken, error) {
	token, err := getUserToken(db, user, tokenValue)
	if err != nil {
		return nil, err
	}
	if err := requireTokenUpdateAccess(db, user, token); err != nil {
		return nil, err
	}

	token.Label = utils.SanitizeShareLabel(label)
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(token).Error; err != nil {
			return errors.New("failed to update label for share token")
		}
		return recordShareUpdate(tx, db, user, token, "label")
	})
	if err != nil {
		return nil, err
	}
	return token, nil
}

func hashSharePassword(password *string) (*string, error) {
	var hashedPassword *string = nil
	if password != nil {
		hashedPassBytes, err := bcrypt.GenerateFromPassword([]byte(*password), 12)
		if err != nil {
			return nil, errors.New("failed to generate hash for share password")
		}
		hashedStr := string(hashedPassBytes)
		hashedPassword = &hashedStr
	}

	return hashedPassword, nil
}

func getUserToken(db *gorm.DB, user *models.User, tokenValue string) (*models.ShareToken, error) {
	if user == nil {
		return nil, auth.ErrUnauthorized
	}
	var token models.ShareToken
	query := db.Where("share_tokens.value = ?", tokenValue)
	if !user.Admin {
		query = query.Where("share_tokens.owner_id = ?", user.ID)
	}
	err := query.First(&token).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("share not found")
		}
		return nil, errors.New("failed to get user share token from database")
	}
	return &token, nil
}

func shareTokenScopeAlbumID(db *gorm.DB, token *models.ShareToken) (int, error) {
	if token == nil {
		return 0, authorization.ErrShareInvalid
	}
	hasAlbum := token.AlbumID != nil
	hasMedia := token.MediaID != nil
	if hasAlbum == hasMedia {
		return 0, authorization.ErrShareInvalid
	}
	if hasAlbum {
		var album models.Album
		if err := db.Select("id").Take(&album, *token.AlbumID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return 0, authorization.ErrShareInvalid
			}
			return 0, err
		}
		return album.ID, nil
	}
	var media models.Media
	if err := db.Select("id", "album_id").Take(&media, *token.MediaID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, authorization.ErrShareInvalid
		}
		return 0, err
	}
	return media.AlbumID, nil
}

func requireTokenUpdateAccess(db *gorm.DB, user *models.User, token *models.ShareToken) error {
	if user == nil {
		return auth.ErrUnauthorized
	}
	scopeAlbumID, err := shareTokenScopeAlbumID(db, token)
	if err != nil {
		return err
	}
	if user.Admin {
		return nil
	}
	allowed, err := authorization.NewService(db).Can(user, scopeAlbumID, authorization.PermissionShare)
	if err != nil {
		return err
	}
	if !allowed {
		return errors.New("forbidden")
	}
	return nil
}

func recordShareUpdate(tx *gorm.DB, db *gorm.DB, user *models.User, token *models.ShareToken, field string) error {
	details := map[string]any{
		"share_id": token.ID,
		"field":    field,
	}
	if token.AlbumID != nil {
		details["album_id"] = *token.AlbumID
	}
	if token.MediaID != nil {
		details["media_id"] = *token.MediaID
	}
	recorder := authorization.AuditRecorder{DB: db}
	if err := recorder.Record(tx, user, "share.update", "share", &token.ID, "success", details); err != nil {
		return err
	}
	return recorder.RecordAdminBypass(tx, user, "share", &token.ID, "share.update")
}
