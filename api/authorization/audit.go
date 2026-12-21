package authorization

import (
	"encoding/json"
	"strings"

	"github.com/photoview/photoview/api/graphql/models"
	"gorm.io/gorm"
)

type AuditRecorder struct {
	DB *gorm.DB
}

var sensitiveDetailFragments = []string{
	"token",
	"password",
	"secret",
	"cookie",
	"path",
	"query",
}

func sanitizeAuditDetails(details map[string]any) map[string]any {
	if len(details) == 0 {
		return map[string]any{}
	}

	clean := make(map[string]any, len(details))
	for key, value := range details {
		lower := strings.ToLower(key)
		sensitive := false
		for _, fragment := range sensitiveDetailFragments {
			if strings.Contains(lower, fragment) {
				sensitive = true
				break
			}
		}
		if !sensitive {
			clean[key] = value
		}
	}
	return clean
}

func (a AuditRecorder) Record(tx *gorm.DB, actor *models.User, action, targetType string, targetID *int, result string, details map[string]any) error {
	db := tx
	if db == nil {
		db = a.DB
	}
	if result == "" {
		result = "success"
	}

	encoded, err := json.Marshal(sanitizeAuditDetails(details))
	if err != nil {
		return err
	}

	event := models.AuditEvent{
		Action:     action,
		TargetType: targetType,
		TargetID:   targetID,
		Result:     result,
		Details:    string(encoded),
	}
	if actor != nil {
		event.ActorUserID = &actor.ID
		event.ActorUsername = actor.Username
	}
	return db.Create(&event).Error
}

func (a AuditRecorder) RecordAdminBypass(tx *gorm.DB, actor *models.User, targetType string, targetID *int, operation string) error {
	if actor == nil || !actor.Admin {
		return nil
	}
	return a.Record(tx, actor, "admin.bypass", targetType, targetID, "success", map[string]any{
		"operation": operation,
	})
}
