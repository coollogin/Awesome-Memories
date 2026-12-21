package server

import (
	"net/http"
	"strings"

	"github.com/gorilla/mux"
	"github.com/photoview/photoview/api/maintenance"
)

func MaintenanceMiddleware(gate *maintenance.Gate, apiPath string) mux.MiddlewareFunc {
	base := strings.TrimRight(apiPath, "/")
	if base == "" {
		base = "/"
	}
	restorePath := "/admin/database/restore"
	if base != "/" {
		restorePath = base + restorePath
	}

	protect := func(r *http.Request) bool {
		path := r.URL.Path
		matchesAPI := path == base || (base != "/" && strings.HasPrefix(path, base+"/"))
		if base == "/" {
			matchesAPI = strings.HasPrefix(path, "/")
		}
		protected := matchesAPI || strings.HasPrefix(path, "/photo/webapi/")
		if !protected {
			return false
		}
		if r.Method == http.MethodPost && path == restorePath {
			return false
		}
		return true
	}
	return gate.MiddlewareWithLongLived(protect, func(r *http.Request) bool {
		return strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
	})
}
