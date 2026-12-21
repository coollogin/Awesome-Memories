package routes

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/gorilla/mux"
	"github.com/photoview/photoview/api/database/backup"
	"github.com/photoview/photoview/api/graphql/auth"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/log"
)

const defaultDatabaseBackupUploadLimit int64 = 4 << 30

type DatabaseBackupHandler struct {
	service        *backup.Service
	coordinator    backup.RestoreCoordinator
	MaxUploadBytes int64
}

func NewDatabaseBackupHandler(service *backup.Service, coordinator backup.RestoreCoordinator) *DatabaseBackupHandler {
	return &DatabaseBackupHandler{
		service:        service,
		coordinator:    coordinator,
		MaxUploadBytes: defaultDatabaseBackupUploadLimit,
	}
}

func (h *DatabaseBackupHandler) Register(router *mux.Router) {
	router.HandleFunc("/admin/database/backup", h.requireAdmin(h.handleExport)).Methods(http.MethodGet)
	router.HandleFunc("/admin/database/restore", h.requireAdmin(h.handleRestore)).Methods(http.MethodPost)
}

func (h *DatabaseBackupHandler) requireAdmin(next func(http.ResponseWriter, *http.Request, *models.User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user := auth.UserFromContext(r.Context())
		if user == nil {
			writeBackupJSONError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
			return
		}
		if !user.Admin {
			writeBackupJSONError(w, http.StatusForbidden, "forbidden", "admin access required")
			return
		}
		if r.Header.Get("X-Requested-With") != "XMLHttpRequest" {
			writeBackupJSONError(w, http.StatusForbidden, "forbidden", "missing required request header")
			return
		}
		next(w, r, user)
	}
}

func (h *DatabaseBackupHandler) handleExport(w http.ResponseWriter, r *http.Request, user *models.User) {
	result, err := h.service.Export(r.Context(), user)
	if err != nil {
		if errors.Is(err, backup.ErrBusy) {
			writeBackupJSONError(w, http.StatusConflict, "busy", "another database operation is in progress")
			return
		}
		log.Error(r.Context(), "database backup export failed", "error", err)
		writeBackupJSONError(w, http.StatusInternalServerError, "export_failed", "failed to export database backup")
		return
	}
	defer os.Remove(result.Path)

	file, err := os.Open(result.Path)
	if err != nil {
		log.Error(r.Context(), "open database backup archive failed", "error", err)
		writeBackupJSONError(w, http.StatusInternalServerError, "export_failed", "failed to export database backup")
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		log.Error(r.Context(), "stat database backup archive failed", "error", err)
		writeBackupJSONError(w, http.StatusInternalServerError, "export_failed", "failed to export database backup")
		return
	}

	filename := fmt.Sprintf("awesome-memories-backup-%s.ambackup", time.Now().UTC().Format("20060102-150405"))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(w, file); err != nil {
		log.Error(r.Context(), "stream database backup archive failed", "error", err)
	}
}

func (h *DatabaseBackupHandler) handleRestore(w http.ResponseWriter, r *http.Request, user *models.User) {
	limit := h.MaxUploadBytes
	r.Body = http.MaxBytesReader(w, r.Body, limit+(1<<20))

	reader, err := r.MultipartReader()
	if err != nil {
		if isMaxBytesError(err) {
			writeBackupJSONError(w, http.StatusRequestEntityTooLarge, "file_too_large", "backup archive is too large")
			return
		}
		writeBackupJSONError(w, http.StatusBadRequest, "invalid_archive", "invalid backup archive")
		return
	}

	var uploadPath string
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			if isMaxBytesError(err) {
				writeBackupJSONError(w, http.StatusRequestEntityTooLarge, "file_too_large", "backup archive is too large")
				return
			}
			writeBackupJSONError(w, http.StatusBadRequest, "invalid_archive", "invalid backup archive")
			return
		}
		if part.FormName() != "file" {
			part.Close()
			continue
		}
		path, _, storeErr := h.service.StoreUpload(part, limit)
		part.Close()
		if storeErr != nil {
			if errors.Is(storeErr, backup.ErrUploadTooLarge) || isMaxBytesError(storeErr) {
				writeBackupJSONError(w, http.StatusRequestEntityTooLarge, "file_too_large", "backup archive is too large")
				return
			}
			log.Error(r.Context(), "store database backup upload failed", "error", storeErr)
			writeBackupJSONError(w, http.StatusInternalServerError, "restore_failed", "failed to restore database backup")
			return
		}
		uploadPath = path
		break
	}

	if uploadPath == "" {
		writeBackupJSONError(w, http.StatusBadRequest, "invalid_archive", "invalid backup archive")
		return
	}
	defer os.Remove(uploadPath)

	summary, err := h.service.Restore(r.Context(), uploadPath, user, h.coordinator)
	if err != nil {
		log.Error(r.Context(), "database restore failed", "error", err)
		writeBackupRestoreError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(summary)
}

func isMaxBytesError(err error) bool {
	var maxErr *http.MaxBytesError
	return errors.As(err, &maxErr)
}

func writeBackupRestoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, backup.ErrInvalidArchive):
		writeBackupJSONError(w, http.StatusBadRequest, "invalid_archive", "invalid backup archive")
	case errors.Is(err, backup.ErrUploadTooLarge):
		writeBackupJSONError(w, http.StatusRequestEntityTooLarge, "file_too_large", "backup archive is too large")
	case errors.Is(err, backup.ErrBusy):
		writeBackupJSONError(w, http.StatusConflict, "busy", "another database operation is in progress")
	case errors.Is(err, backup.ErrScannerActive):
		writeBackupJSONError(w, http.StatusConflict, "scanner_active", "scanner must be idle before restoring the database")
	case errors.Is(err, backup.ErrSafetyBackup), errors.Is(err, backup.ErrRestoreFailed):
		writeBackupJSONError(w, http.StatusInternalServerError, "restore_failed", "failed to restore database backup")
	default:
		writeBackupJSONError(w, http.StatusInternalServerError, "restore_failed", "failed to restore database backup")
	}
}

func writeBackupJSONError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"error": message,
		"code":  code,
	})
}
