package actions

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/graphql/models"
	"gorm.io/gorm"
)

func requireAdmin(actor *models.User) error {
	if actor == nil {
		return errors.New("unauthorized")
	}
	if !actor.Admin {
		return errors.New("forbidden")
	}
	return nil
}

func normalizeGroupName(name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	length := utf8.RuneCountInString(trimmed)
	if length == 0 || length > 128 {
		return "", errors.New("group name must be between 1 and 128 characters")
	}
	return trimmed, nil
}

func normalizeGroupDescription(description *string) *string {
	if description == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*description)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func findGroup(db *gorm.DB, groupID int) (*models.Group, error) {
	var group models.Group
	if err := db.First(&group, groupID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("group not found")
		}
		return nil, err
	}
	return &group, nil
}

func findUser(db *gorm.DB, userID int) (*models.User, error) {
	var user models.User
	if err := db.First(&user, userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("user not found")
		}
		return nil, err
	}
	return &user, nil
}

func groupNameExists(db *gorm.DB, name string, exceptID int) (bool, error) {
	var count int64
	query := db.Model(&models.Group{}).Where("name = ?", name)
	if exceptID > 0 {
		query = query.Where("id <> ?", exceptID)
	}
	if err := query.Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func ListGroups(db *gorm.DB, actor *models.User) ([]*models.Group, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	groups := make([]*models.Group, 0)
	err := db.Order("id ASC").Find(&groups).Error
	return groups, err
}

func GetGroup(db *gorm.DB, actor *models.User, groupID int) (*models.Group, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	return findGroup(db, groupID)
}

func ListGroupMembers(db *gorm.DB, actor *models.User, groupID int) ([]*models.User, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	if _, err := findGroup(db, groupID); err != nil {
		return nil, err
	}
	users := make([]*models.User, 0)
	err := db.Model(&models.User{}).
		Joins("JOIN group_members ON group_members.user_id = users.id").
		Where("group_members.group_id = ?", groupID).
		Order("users.username ASC, users.id ASC").
		Find(&users).Error
	return users, err
}

func CreateGroup(db *gorm.DB, actor *models.User, name string, description *string) (*models.Group, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	normalizedName, err := normalizeGroupName(name)
	if err != nil {
		return nil, err
	}
	normalizedDescription := normalizeGroupDescription(description)

	var group *models.Group
	err = db.Transaction(func(tx *gorm.DB) error {
		exists, err := groupNameExists(tx, normalizedName, 0)
		if err != nil {
			return err
		}
		if exists {
			return errors.New("group name already exists")
		}

		group = &models.Group{Name: normalizedName, Description: normalizedDescription}
		if err := tx.Create(group).Error; err != nil {
			return err
		}
		return (authorization.AuditRecorder{DB: db}).Record(tx, actor, "group.create", "group", &group.ID, "success", map[string]any{
			"group_id":        group.ID,
			"name":            group.Name,
			"has_description": group.Description != nil,
		})
	})
	if err != nil {
		return nil, err
	}
	return group, nil
}

func UpdateGroup(db *gorm.DB, actor *models.User, groupID int, name, description *string) (*models.Group, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	if name == nil && description == nil {
		return nil, errors.New("no updates requested")
	}

	var normalizedName *string
	if name != nil {
		value, err := normalizeGroupName(*name)
		if err != nil {
			return nil, err
		}
		normalizedName = &value
	}

	var updated *models.Group
	err := db.Transaction(func(tx *gorm.DB) error {
		existing, err := findGroup(tx, groupID)
		if err != nil {
			return err
		}
		if normalizedName != nil {
			exists, err := groupNameExists(tx, *normalizedName, groupID)
			if err != nil {
				return err
			}
			if exists {
				return errors.New("group name already exists")
			}
		}

		updates := map[string]any{}
		if normalizedName != nil {
			updates["name"] = *normalizedName
		}
		if description != nil {
			updates["description"] = normalizeGroupDescription(description)
		}
		if err := tx.Model(existing).Updates(updates).Error; err != nil {
			return err
		}
		reloaded, err := findGroup(tx, groupID)
		if err != nil {
			return err
		}
		updated = reloaded
		return (authorization.AuditRecorder{DB: db}).Record(tx, actor, "group.update", "group", &groupID, "success", map[string]any{
			"group_id":            groupID,
			"before_name":         existing.Name,
			"after_name":          reloaded.Name,
			"description_changed": description != nil,
		})
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func DeleteGroup(db *gorm.DB, actor *models.User, groupID int) (*models.Group, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	var deleted *models.Group
	err := db.Transaction(func(tx *gorm.DB) error {
		group, err := findGroup(tx, groupID)
		if err != nil {
			return err
		}
		var memberCount int64
		if err := tx.Model(&models.GroupMember{}).Where("group_id = ?", groupID).Count(&memberCount).Error; err != nil {
			return err
		}
		var ruleCount int64
		if err := tx.Model(&models.AlbumACLEntry{}).Where("group_id = ?", groupID).Count(&ruleCount).Error; err != nil {
			return err
		}
		members, err := ListGroupMembers(tx, actor, groupID)
		if err != nil {
			return err
		}
		if err := tx.Delete(group).Error; err != nil {
			return err
		}
		group.Members = members
		deleted = group
		return (authorization.AuditRecorder{DB: db}).Record(tx, actor, "group.delete", "group", &groupID, "success", map[string]any{
			"group_id":     groupID,
			"name":         group.Name,
			"member_count": memberCount,
			"rule_count":   ruleCount,
		})
	})
	if err != nil {
		return nil, err
	}
	return deleted, nil
}

func AddUserToGroup(db *gorm.DB, actor *models.User, groupID, userID int) (*models.Group, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	var group *models.Group
	err := db.Transaction(func(tx *gorm.DB) error {
		loadedGroup, err := findGroup(tx, groupID)
		if err != nil {
			return err
		}
		user, err := findUser(tx, userID)
		if err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&models.GroupMember{}).
			Where("group_id = ? AND user_id = ?", groupID, userID).
			Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return errors.New("user is already a member of the group")
		}
		member := models.GroupMember{GroupID: groupID, UserID: userID, CreatedAt: time.Now().UTC()}
		if err := tx.Create(&member).Error; err != nil {
			return err
		}
		group = loadedGroup
		return (authorization.AuditRecorder{DB: db}).Record(tx, actor, "group.member.add", "group", &groupID, "success", map[string]any{
			"group_id":   groupID,
			"group_name": loadedGroup.Name,
			"user_id":    userID,
			"username":   user.Username,
		})
	})
	if err != nil {
		return nil, err
	}
	return group, nil
}

func RemoveUserFromGroup(db *gorm.DB, actor *models.User, groupID, userID int) (*models.Group, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	var group *models.Group
	err := db.Transaction(func(tx *gorm.DB) error {
		loadedGroup, err := findGroup(tx, groupID)
		if err != nil {
			return err
		}
		result := tx.Where("group_id = ? AND user_id = ?", groupID, userID).Delete(&models.GroupMember{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return errors.New("group member not found")
		}
		group = loadedGroup
		return (authorization.AuditRecorder{DB: db}).Record(tx, actor, "group.member.remove", "group", &groupID, "success", map[string]any{
			"group_id":   groupID,
			"group_name": loadedGroup.Name,
			"user_id":    userID,
		})
	})
	if err != nil {
		return nil, err
	}
	return group, nil
}
