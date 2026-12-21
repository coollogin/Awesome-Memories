package actions

import (
	"errors"

	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/graphql/models"
	"gorm.io/gorm"
)

var ErrInvalidACLMask = errors.New("invalid ACL permission mask")

func validateACLMasks(allow, deny authorization.Permission) error {
	if allow&^authorization.PermissionAll != 0 || deny&^authorization.PermissionAll != 0 {
		return ErrInvalidACLMask
	}
	if allow&deny != 0 {
		return ErrInvalidACLMask
	}
	return nil
}

func validateACLPrincipal(userID, groupID *int) (string, int, error) {
	hasUser := userID != nil
	hasGroup := groupID != nil
	if hasUser == hasGroup {
		return "", 0, errors.New("exactly one of userId or groupId is required")
	}
	if hasUser {
		if *userID <= 0 {
			return "", 0, errors.New("invalid user id")
		}
		return "user", *userID, nil
	}
	if *groupID <= 0 {
		return "", 0, errors.New("invalid group id")
	}
	return "group", *groupID, nil
}

func aclPrincipalDetails(details map[string]any, principalType string, principalID int) {
	details["principal_type"] = principalType
	if principalType == "group" {
		details["group_id"] = principalID
	} else {
		details["user_id"] = principalID
	}
}

func ListAlbumACL(db *gorm.DB, actor *models.User, albumID int) ([]*models.AlbumACLEntry, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	var entries []*models.AlbumACLEntry = make([]*models.AlbumACLEntry, 0)
	err := db.Preload("User").Preload("Group").
		Where("album_id = ? AND (user_id IS NOT NULL OR group_id IS NOT NULL)", albumID).
		Order("id ASC").
		Find(&entries).Error
	return entries, err
}

func ListPrincipalAlbumACL(db *gorm.DB, actor *models.User, userID, groupID *int) ([]*models.AlbumACLEntry, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	principalType, principalID, err := validateACLPrincipal(userID, groupID)
	if err != nil {
		return nil, err
	}
	if principalType == "user" {
		if _, err := findUser(db, principalID); err != nil {
			return nil, err
		}
	} else {
		if _, err := findGroup(db, principalID); err != nil {
			return nil, err
		}
	}

	entries := make([]*models.AlbumACLEntry, 0)
	query := db.Preload("User").Preload("Group").Order("album_id ASC, id ASC")
	if principalType == "user" {
		query = query.Where("user_id = ? AND group_id IS NULL", principalID)
	} else {
		query = query.Where("group_id = ? AND user_id IS NULL", principalID)
	}
	if err := query.Find(&entries).Error; err != nil {
		return nil, err
	}
	return entries, nil
}

func ListUserAlbumAccess(db *gorm.DB, actor *models.User, userID int) ([]authorization.AlbumAccessDecision, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	target, err := findUser(db, userID)
	if err != nil {
		return nil, err
	}
	return authorization.NewService(db).EffectiveAlbumAccess(target)
}

func EffectiveAlbumPermissions(db *gorm.DB, actor *models.User, targetUserID, albumID int) ([]authorization.Decision, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	var target models.User
	if err := db.First(&target, targetUserID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("user not found")
		}
		return nil, err
	}
	return authorization.NewService(db).Effective(&target, albumID)
}

func MyAlbumPermissions(db *gorm.DB, actor *models.User, albumID int) ([]authorization.Decision, error) {
	if actor == nil {
		return nil, errors.New("unauthorized")
	}
	return authorization.NewService(db).Effective(actor, albumID)
}

func SetAlbumACL(db *gorm.DB, actor *models.User, albumID, userID int, allow, deny authorization.Permission) (*models.AlbumACLEntry, error) {
	return SetAlbumACLPrincipal(db, actor, albumID, &userID, nil, allow, deny)
}

func SetAlbumACLPrincipal(db *gorm.DB, actor *models.User, albumID int, userID, groupID *int, allow, deny authorization.Permission) (*models.AlbumACLEntry, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	if err := validateACLMasks(allow, deny); err != nil {
		return nil, err
	}
	principalType, principalID, err := validateACLPrincipal(userID, groupID)
	if err != nil {
		return nil, err
	}

	if principalType == "user" {
		if _, err := findUser(db, principalID); err != nil {
			return nil, err
		}
	} else {
		if _, err := findGroup(db, principalID); err != nil {
			return nil, err
		}
	}

	var album models.Album
	if err := db.Select("id").First(&album, albumID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("album not found")
		}
		return nil, err
	}

	if allow == 0 && deny == 0 {
		if _, err := DeleteAlbumACLPrincipal(db, actor, albumID, userID, groupID); err != nil {
			return nil, err
		}
		return nil, nil
	}

	var result *models.AlbumACLEntry
	err = db.Transaction(func(tx *gorm.DB) error {
		var existing models.AlbumACLEntry
		var query *gorm.DB
		if principalType == "user" {
			query = tx.Where("album_id = ? AND user_id = ? AND group_id IS NULL", albumID, principalID)
		} else {
			query = tx.Where("album_id = ? AND group_id = ? AND user_id IS NULL", albumID, principalID)
		}
		err := query.First(&existing).Error
		action := "acl.set"
		details := map[string]any{
			"album_id": albumID,
			"allow":    allow.Names(),
			"deny":     deny.Names(),
		}
		aclPrincipalDetails(details, principalType, principalID)
		entry := models.AlbumACLEntry{
			AlbumID:         albumID,
			AllowMask:       int(allow),
			DenyMask:        int(deny),
			CreatedByUserID: &actor.ID,
			UpdatedByUserID: &actor.ID,
		}
		if principalType == "user" {
			entry.UserID = &principalID
		} else {
			entry.GroupID = &principalID
		}
		switch {
		case err == nil:
			entry.ID = existing.ID
			entry.CreatedAt = existing.CreatedAt
			entry.CreatedByUserID = existing.CreatedByUserID
			details["before_allow"] = authorization.Permission(existing.AllowMask).Names()
			details["before_deny"] = authorization.Permission(existing.DenyMask).Names()
			if err := tx.Model(&existing).Updates(map[string]any{
				"allow_mask":         int(allow),
				"deny_mask":          int(deny),
				"updated_by_user_id": actor.ID,
			}).Error; err != nil {
				return err
			}
			var updated models.AlbumACLEntry
			if err := tx.First(&updated, existing.ID).Error; err != nil {
				return err
			}
			result = &updated
		case errors.Is(err, gorm.ErrRecordNotFound):
			if err := tx.Create(&entry).Error; err != nil {
				return err
			}
			result = &entry
		default:
			return err
		}
		recorder := authorization.AuditRecorder{DB: db}
		if err := recorder.Record(tx, actor, action, "album", &albumID, "success", details); err != nil {
			return err
		}
		return recorder.RecordAdminBypass(tx, actor, "album", &albumID, action)
	})
	if err != nil {
		return nil, err
	}
	if result != nil {
		if err := db.Preload("User").Preload("Group").First(result, result.ID).Error; err != nil {
			return nil, err
		}
	}
	return result, nil
}

func DeleteAlbumACL(db *gorm.DB, actor *models.User, albumID, userID int) (bool, error) {
	return DeleteAlbumACLPrincipal(db, actor, albumID, &userID, nil)
}

func DeleteAlbumACLPrincipal(db *gorm.DB, actor *models.User, albumID int, userID, groupID *int) (bool, error) {
	if err := requireAdmin(actor); err != nil {
		return false, err
	}
	principalType, principalID, err := validateACLPrincipal(userID, groupID)
	if err != nil {
		return false, err
	}
	deleted := false
	err = db.Transaction(func(tx *gorm.DB) error {
		var existing models.AlbumACLEntry
		var query *gorm.DB
		if principalType == "user" {
			query = tx.Where("album_id = ? AND user_id = ? AND group_id IS NULL", albumID, principalID)
		} else {
			query = tx.Where("album_id = ? AND group_id = ? AND user_id IS NULL", albumID, principalID)
		}
		err := query.First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := tx.Delete(&existing).Error; err != nil {
			return err
		}
		deleted = true
		details := map[string]any{
			"album_id":     albumID,
			"before_allow": authorization.Permission(existing.AllowMask).Names(),
			"before_deny":  authorization.Permission(existing.DenyMask).Names(),
		}
		aclPrincipalDetails(details, principalType, principalID)
		recorder := authorization.AuditRecorder{DB: db}
		if err := recorder.Record(tx, actor, "acl.delete", "album", &albumID, "success", details); err != nil {
			return err
		}
		return recorder.RecordAdminBypass(tx, actor, "album", &albumID, "acl.delete")
	})
	return deleted, err
}
