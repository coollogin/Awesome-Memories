package dsphoto

import (
	"net/http"
	"strings"
)

type apiInfo struct {
	Path       string `json:"path"`
	MinVersion int    `json:"minVersion"`
	MaxVersion int    `json:"maxVersion"`
}

var queryAPIs = map[string]apiInfo{
	"SYNO.API.Info":              {Path: "query.php", MinVersion: 1, MaxVersion: 1},
	"SYNO.PhotoStation.Auth":     {Path: "auth.php", MinVersion: 1, MaxVersion: 1},
	"SYNO.PhotoStation.Info":     {Path: "info.php", MinVersion: 1, MaxVersion: 1},
	"SYNO.PhotoStation.Album":    {Path: "album.php", MinVersion: 1, MaxVersion: 1},
	"SYNO.PhotoStation.Photo":    {Path: "photo.php", MinVersion: 1, MaxVersion: 1},
	"SYNO.PhotoStation.Thumb":    {Path: "thumb.php", MinVersion: 1, MaxVersion: 1},
	"SYNO.PhotoStation.Download": {Path: "download.php", MinVersion: 1, MaxVersion: 1},
}

func (h *handler) handleQuery(w http.ResponseWriter, r *http.Request) {
	p, code := requestParams(r, true)
	if code != 0 {
		writeError(w, code)
		return
	}
	method, code := parseCall(p, "SYNO.API.Info", []string{"query"})
	if code != 0 {
		writeError(w, code)
		return
	}
	setLogMethod(w, method)

	query := strings.TrimSpace(p.merged.Get("query"))
	result := make(map[string]apiInfo)
	if query == "" || query == "all" {
		for name, info := range queryAPIs {
			result[name] = info
		}
	} else {
		for _, raw := range strings.Split(query, ",") {
			name := strings.TrimSpace(raw)
			if info, ok := queryAPIs[name]; ok {
				result[name] = info
			}
		}
	}
	writeSuccess(w, result)
}
