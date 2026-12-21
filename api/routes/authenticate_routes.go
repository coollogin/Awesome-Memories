package routes

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/graphql/auth"
	"github.com/photoview/photoview/api/graphql/models"
	"gorm.io/gorm"
)

const internalServerError = "internal server error"

var errShareAuth = errors.New("share token authorization failed")

func authenticateMedia(media *models.Media, db *gorm.DB, r *http.Request, perm authorization.Permission) (success bool, responseMessage string, responseStatus int, errorMessage error) {
	user := auth.UserFromContext(r.Context())

	if user != nil {
		allowed, err := authorization.NewService(db).CanMedia(user, media, perm)
		if err != nil {
			return false, internalServerError, http.StatusInternalServerError, err
		}
		if !allowed {
			return false, "invalid credentials", http.StatusForbidden, nil
		}
		if perm == authorization.PermissionDownload {
			if err := (authorization.AuditRecorder{DB: db}).RecordAdminBypass(nil, user, "media", &media.ID, "download"); err != nil {
				return false, internalServerError, http.StatusInternalServerError, err
			}
		}
	} else {
		success, _, err := shareTokenFromRequest(db, r, &media.ID, &media.AlbumID, perm)
		if !success {
			if errors.Is(err, authorization.ErrShareInvalid) || errors.Is(err, errShareAuth) {
				return false, "unauthorized", http.StatusForbidden, err
			}
			return false, internalServerError, http.StatusInternalServerError, err
		}
	}

	return true, "success", http.StatusAccepted, nil
}

func authenticateAlbum(album *models.Album, db *gorm.DB, r *http.Request, perm authorization.Permission) (success bool, responseMessage string, responseStatus int, errorMessage error) {
	user := auth.UserFromContext(r.Context())

	if user != nil {
		allowed, err := authorization.NewService(db).Can(user, album.ID, perm)
		if err != nil {
			return false, internalServerError, http.StatusInternalServerError, err
		}
		if !allowed {
			return false, "invalid credentials", http.StatusForbidden, nil
		}
		if perm == authorization.PermissionDownload {
			if err := (authorization.AuditRecorder{DB: db}).RecordAdminBypass(nil, user, "album", &album.ID, "download"); err != nil {
				return false, internalServerError, http.StatusInternalServerError, err
			}
		}
	} else {
		success, _, err := shareTokenFromRequest(db, r, nil, &album.ID, perm)
		if !success {
			if errors.Is(err, authorization.ErrShareInvalid) || errors.Is(err, errShareAuth) {
				return false, "unauthorized", http.StatusForbidden, err
			}
			return false, internalServerError, http.StatusInternalServerError, err
		}
	}

	return true, "success", http.StatusAccepted, nil
}

func shareTokenFromRequest(db *gorm.DB, r *http.Request, mediaID *int, albumID *int, perm authorization.Permission) (bool, bool, error) {
	token := r.URL.Query().Get("token")
	if token == "" {
		return false, false, fmt.Errorf("%w: share token not provided", errShareAuth)
	}

	service := authorization.NewService(db)
	state, err := service.ValidateShareToken(token, time.Now().UTC())
	if err != nil {
		return false, false, err
	}

	password := ""
	if cookie, err := r.Cookie(fmt.Sprintf("share-token-pw-%s", token)); err == nil {
		password = cookie.Value
	}
	passwordOK, err := authorization.CheckSharePassword(state.Token, password)
	if err != nil {
		return false, false, err
	}
	if !passwordOK {
		return false, false, fmt.Errorf("%w: share token password invalid", errShareAuth)
	}

	targetAlbumID := 0
	if albumID != nil {
		targetAlbumID = *albumID
	}
	allowed, err := service.CanShareToken(state, targetAlbumID, mediaID, perm)
	if err != nil {
		return false, false, err
	}
	if !allowed {
		return false, false, fmt.Errorf("%w: share token does not grant access", errShareAuth)
	}

	return true, true, nil
}
