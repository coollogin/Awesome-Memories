package routes

import (
	"net/http"
	"os"
	"strings"

	"github.com/gorilla/mux"
	"gorm.io/gorm"

	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/log"
	"github.com/photoview/photoview/api/scanner"
	"github.com/photoview/photoview/api/scanner/media_type"
)

func isWebCompatibleContentType(contentType string) bool {
	for _, webMime := range media_type.WebMimetypes {
		if strings.EqualFold(contentType, webMime) {
			return true
		}
	}
	return false
}

func RegisterPhotoRoutes(db *gorm.DB, router *mux.Router) {
	router.HandleFunc("/preview/{name}", photoHandler(db, true))
	router.HandleFunc("/{name}", photoHandler(db, false))
}

func previewThumbnailFallback(db *gorm.DB, media *models.Media) (string, string, bool) {
	var thumbnail models.MediaURL
	err := db.Where(
		"media_id = ? AND purpose IN ?",
		media.ID,
		[]models.MediaPurpose{models.PhotoThumbnail, models.VideoThumbnail},
	).First(&thumbnail).Error
	if err != nil {
		return "", "", false
	}

	thumbnail.Media = media
	thumbnailPath, err := thumbnail.CachedPath()
	if err != nil {
		return "", "", false
	}
	if _, err := os.Stat(thumbnailPath); err != nil {
		return "", "", false
	}

	return thumbnailPath, thumbnail.ContentType, true
}

func photoHandler(db *gorm.DB, preview bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		mediaName := mux.Vars(r)["name"]

		var mediaURL models.MediaURL
		result := db.Model(&models.MediaURL{}).Joins("Media").Select("media_urls.*").Where("media_urls.media_name = ?", mediaName).Scan(&mediaURL)
		if err := result.Error; err != nil {
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte("404"))
			return
		}

		media := mediaURL.Media
		if media == nil {
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte("404 - Media not found"))
			return
		}

		if preview && mediaURL.Purpose == models.MediaOriginal && !isWebCompatibleContentType(mediaURL.ContentType) {
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte("404"))
			return
		}

		requiredPermission := authorization.PermissionRead
		if !preview && mediaURL.Purpose == models.MediaOriginal {
			requiredPermission = authorization.PermissionDownload
		}

		if success, response, status, err := authenticateMedia(media, db, r, requiredPermission); !success {
			if err != nil {
				log.Warn(r.Context(), "Unauthorized access to photo", "reason", err)
			}
			w.WriteHeader(status)
			w.Write([]byte(response))
			return
		}

		cachedPath, err := mediaURL.CachedPath()
		if err != nil {
			log.Error(r.Context(), "error getting cached path for media URL", "error", err)
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte(internalServerError))
			return
		}

		if _, err := os.Stat(cachedPath); os.IsNotExist((err)) {
			servedFallback := false
			if preview && mediaURL.Purpose == models.MediaOriginal {
				if fallbackPath, fallbackContentType, ok := previewThumbnailFallback(db, media); ok {
					cachedPath = fallbackPath
					mediaURL.ContentType = fallbackContentType
					servedFallback = true
				}
			}

			if !servedFallback {
				// err := db.Transaction(func(tx *gorm.DB) error {
				if err = scanner.ProcessSingleMediaFunc(r.Context(), db, media); err != nil {
					log.Error(r.Context(), "processing image not found in cache",
						"media_cache_path", cachedPath,
						"error", err)
					w.WriteHeader(http.StatusInternalServerError)
					w.Write([]byte(internalServerError))
					return
				}

				if _, err = os.Stat(cachedPath); err != nil {
					log.Error(r.Context(), "after reprocessing image not found in cache",
						"media_cache_path", cachedPath,
						"error", err)
					w.WriteHeader(http.StatusInternalServerError)
					w.Write([]byte(internalServerError))
					return
				}
			}
		}

		// Allow caching the resource
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		if mediaURL.ContentType != "" {
			w.Header().Set("Content-Type", mediaURL.ContentType)
		}

		http.ServeFile(w, r, cachedPath)
	}
}
