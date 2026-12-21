package authorization

import (
	"errors"
	"fmt"
	"time"

	"github.com/photoview/photoview/api/graphql/models"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type ShareAccessState struct {
	Token        *models.ShareToken
	Owner        *models.User
	ScopeAlbumID int
}

var ErrShareInvalid = errors.New("share token is invalid")
var ErrShareExpired = fmt.Errorf("%w: expired", ErrShareInvalid)

func (s *Service) ValidateShareToken(value string, now time.Time) (*ShareAccessState, error) {
	if value == "" {
		return nil, ErrShareInvalid
	}

	var token models.ShareToken
	if err := s.DB.Where("value = ?", value).Take(&token).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrShareInvalid
		}
		return nil, fmt.Errorf("validate share token: %w", err)
	}

	if token.Expire != nil && now.After(*token.Expire) {
		return nil, ErrShareExpired
	}

	hasAlbum := token.AlbumID != nil
	hasMedia := token.MediaID != nil
	if hasAlbum == hasMedia {
		return nil, ErrShareInvalid
	}

	scopeAlbumID := 0
	if hasAlbum {
		var album models.Album
		if err := s.DB.Select("id").Take(&album, *token.AlbumID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, ErrShareInvalid
			}
			return nil, fmt.Errorf("validate share token album: %w", err)
		}
		scopeAlbumID = album.ID
	} else {
		var media models.Media
		if err := s.DB.Select("id", "album_id").Take(&media, *token.MediaID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, ErrShareInvalid
			}
			return nil, fmt.Errorf("validate share token media: %w", err)
		}
		scopeAlbumID = media.AlbumID
	}

	var owner models.User
	if err := s.DB.Take(&owner, token.OwnerID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrShareInvalid
		}
		return nil, fmt.Errorf("validate share token owner: %w", err)
	}

	if !owner.Admin {
		allowed, err := s.Can(&owner, scopeAlbumID, PermissionShare)
		if err != nil {
			return nil, err
		}
		if !allowed {
			return nil, ErrShareInvalid
		}
	}

	return &ShareAccessState{
		Token:        &token,
		Owner:        &owner,
		ScopeAlbumID: scopeAlbumID,
	}, nil
}

func (s *Service) albumWithinScope(scopeAlbumID, targetAlbumID int) (bool, error) {
	if scopeAlbumID <= 0 || targetAlbumID <= 0 {
		return false, nil
	}
	visited := map[int]bool{}
	current := targetAlbumID
	for current != 0 {
		if current == scopeAlbumID {
			return true, nil
		}
		if visited[current] {
			return false, nil
		}
		visited[current] = true

		var row struct {
			ID            int
			ParentAlbumID *int
		}
		err := s.DB.Model(&models.Album{}).
			Select("id", "parent_album_id").
			Where("id = ?", current).
			Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if row.ParentAlbumID == nil {
			return false, nil
		}
		current = *row.ParentAlbumID
	}
	return false, nil
}

func (s *Service) CanShareToken(access *ShareAccessState, targetAlbumID int, targetMediaID *int, perm Permission) (bool, error) {
	if access == nil || access.Token == nil || access.Owner == nil || access.ScopeAlbumID <= 0 {
		return false, nil
	}
	if perm != PermissionRead && perm != PermissionDownload {
		return false, nil
	}

	hasAlbum := access.Token.AlbumID != nil
	hasMedia := access.Token.MediaID != nil
	if hasAlbum == hasMedia {
		return false, nil
	}

	if hasAlbum {
		within, err := s.albumWithinScope(access.ScopeAlbumID, targetAlbumID)
		if err != nil {
			return false, err
		}
		if !within {
			return false, nil
		}
		if targetMediaID != nil {
			var media models.Media
			if err := s.DB.Select("id", "album_id").Take(&media, *targetMediaID).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return false, nil
				}
				return false, err
			}
			if media.AlbumID != targetAlbumID {
				return false, nil
			}
		}
	} else {
		if targetMediaID == nil || *access.Token.MediaID != *targetMediaID {
			return false, nil
		}
		if targetAlbumID != access.ScopeAlbumID {
			return false, nil
		}
	}

	return s.Can(access.Owner, targetAlbumID, perm)
}

func CheckSharePassword(token *models.ShareToken, password string) (bool, error) {
	if token == nil {
		return false, nil
	}
	if token.Password == nil {
		return true, nil
	}
	if err := bcrypt.CompareHashAndPassword([]byte(*token.Password), []byte(password)); err != nil {
		if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			return false, nil
		}
		return false, fmt.Errorf("compare share password: %w", err)
	}
	return true, nil
}
